package chat

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

type LLM interface {
	Stream(ctx context.Context, req StreamRequest) error
}

type StreamRequest struct {
	ConversationID string
	Run            *Run
	UserMessage    *Message
	Assistant      *Message
	Emit           func(Event) error
}

type Config struct {
	WorkerCount int
}

type SubmitMessageRequest struct {
	ClientMessageID string `json:"clientMessageId"`
	Parts           []Part `json:"parts"`
}

type SubmitMessageResponse struct {
	ConversationID string `json:"conversationId"`
	RunID          string `json:"runId"`
	MessageID      string `json:"messageId"`
}

type runControl struct {
	item       workItem
	status     string
	cancelFunc context.CancelFunc
}

type workItem struct {
	ConversationID string
	RunID          string
	UserMessageID  string
	Prompt         string
}

type Service struct {
	store    *Store
	llm      LLM
	queue    chan workItem
	controls map[string]*runControl
	mu       sync.Mutex
}

func NewService(store *Store, llm LLM, cfg Config) *Service {
	if cfg.WorkerCount <= 0 {
		cfg.WorkerCount = 1
	}
	svc := &Service{store: store, llm: llm, queue: make(chan workItem, 128), controls: map[string]*runControl{}}
	for i := 0; i < cfg.WorkerCount; i++ {
		go svc.worker()
	}
	return svc
}

func (s *Service) Store() *Store { return s.store }

func (s *Service) CreateConversation() *ConversationSnapshot { return s.store.CreateConversation() }

func (s *Service) SubmitMessage(ctx context.Context, conversationID string, req SubmitMessageRequest) (*SubmitMessageResponse, error) {
	if _, err := s.store.ConversationSnapshot(conversationID); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	messageID := s.store.NewID("msg")
	runID := s.store.NewID("run")

	msg := &Message{ID: messageID, ClientMessageID: req.ClientMessageID, Role: "user", Parts: copyParts(req.Parts), Status: "sent", CreatedAt: now}
	run := &Run{ID: runID, ConversationID: conversationID, UserMessageID: messageID, Status: "queued", CreatedAt: now, UpdatedAt: now}

	if _, err := s.store.Emit(Event{ConversationID: conversationID, MessageID: messageID, Type: "message.accepted", Data: mustJSON(MessageEnvelope{Message: msg})}); err != nil {
		return nil, err
	}
	if _, err := s.store.Emit(Event{ConversationID: conversationID, RunID: runID, Type: "run.queued", Data: mustJSON(RunEnvelope{Run: run})}); err != nil {
		return nil, err
	}

	item := workItem{ConversationID: conversationID, RunID: runID, UserMessageID: messageID, Prompt: collectPrompt(req.Parts)}
	s.mu.Lock()
	s.controls[runID] = &runControl{item: item, status: "queued"}
	s.mu.Unlock()

	select {
	case s.queue <- item:
		return &SubmitMessageResponse{ConversationID: conversationID, RunID: runID, MessageID: messageID}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (s *Service) CancelRun(runID string) (*Run, error) {
	s.mu.Lock()
	control, ok := s.controls[runID]
	if !ok {
		s.mu.Unlock()
		return nil, fmt.Errorf("run %s not found", runID)
	}
	status := control.status
	item := control.item
	cancelFunc := control.cancelFunc
	switch status {
	case "queued":
		control.status = "cancelled"
	case "running":
		control.status = "cancelling"
	case "cancelling", "cancelled", "completed", "failed":
		s.mu.Unlock()
		snapshot, err := s.store.ConversationSnapshot(item.ConversationID)
		if err != nil {
			return nil, err
		}
		run := snapshot.RunsByID[runID]
		if run == nil {
			return nil, fmt.Errorf("run %s not found", runID)
		}
		return run, nil
	default:
		s.mu.Unlock()
		return nil, fmt.Errorf("unsupported run status %q", status)
	}
	s.mu.Unlock()

	now := time.Now().UTC()
	snapshot, err := s.store.ConversationSnapshot(item.ConversationID)
	if err != nil {
		return nil, err
	}
	currentRun := snapshot.RunsByID[runID]
	createdAt := now
	assistantMessageID := ""
	if currentRun != nil {
		if !currentRun.CreatedAt.IsZero() {
			createdAt = currentRun.CreatedAt
		}
		assistantMessageID = currentRun.AssistantMessageID
	}

	if _, err := s.store.Emit(Event{ConversationID: item.ConversationID, RunID: runID, Type: "run.cancellation_requested", Data: mustJSON(RunEnvelope{Run: &Run{ID: runID, ConversationID: item.ConversationID, UserMessageID: item.UserMessageID, AssistantMessageID: assistantMessageID, Status: "cancelling", CreatedAt: createdAt, UpdatedAt: now}})}); err != nil {
		return nil, err
	}

	if status == "queued" {
		cancelled := &Run{ID: runID, ConversationID: item.ConversationID, UserMessageID: item.UserMessageID, AssistantMessageID: assistantMessageID, Status: "cancelled", CreatedAt: createdAt, UpdatedAt: now}
		if _, err := s.store.Emit(Event{ConversationID: item.ConversationID, RunID: runID, Type: "run.cancelled", Data: mustJSON(RunEnvelope{Run: cancelled})}); err != nil {
			return nil, err
		}
		return cancelled, nil
	}

	if _, err := s.store.Emit(Event{ConversationID: item.ConversationID, RunID: runID, Type: "run.cancelling", Data: mustJSON(RunEnvelope{Run: &Run{ID: runID, ConversationID: item.ConversationID, UserMessageID: item.UserMessageID, AssistantMessageID: assistantMessageID, Status: "cancelling", CreatedAt: createdAt, UpdatedAt: now}})}); err != nil {
		return nil, err
	}
	if cancelFunc != nil {
		cancelFunc()
	}
	snapshot, err = s.store.ConversationSnapshot(item.ConversationID)
	if err != nil {
		return nil, err
	}
	return snapshot.RunsByID[runID], nil
}

func (s *Service) worker() {
	for item := range s.queue {
		s.process(item)
	}
}

func (s *Service) process(item workItem) {
	s.mu.Lock()
	control, ok := s.controls[item.RunID]
	if !ok {
		s.mu.Unlock()
		return
	}
	if control.status == "cancelled" {
		s.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	control.cancelFunc = cancel
	control.status = "running"
	s.mu.Unlock()

	assistantID := s.store.NewID("msg")
	textBlockID := s.store.NewID("blk")
	uiBlockID := s.store.NewID("blk")
	parsedBlockID := s.store.NewID("blk")

	now := time.Now().UTC()
	createdAt := now
	if snapshot, err := s.store.ConversationSnapshot(item.ConversationID); err == nil {
		if currentRun := snapshot.RunsByID[item.RunID]; currentRun != nil && !currentRun.CreatedAt.IsZero() {
			createdAt = currentRun.CreatedAt
		}
	}
	running := &Run{ID: item.RunID, ConversationID: item.ConversationID, UserMessageID: item.UserMessageID, AssistantMessageID: assistantID, Status: "running", CreatedAt: createdAt, UpdatedAt: now}
	assistant := &Message{ID: assistantID, Role: "assistant", Status: "streaming", RunID: item.RunID, CreatedAt: now, BlockIDs: []string{}}

	if _, err := s.store.Emit(Event{ConversationID: item.ConversationID, RunID: item.RunID, Type: "run.started", Data: mustJSON(RunEnvelope{Run: running})}); err != nil {
		cancel()
		return
	}
	if _, err := s.store.Emit(Event{ConversationID: item.ConversationID, RunID: item.RunID, MessageID: assistantID, Type: "message.started", Data: mustJSON(MessageEnvelope{Message: assistant})}); err != nil {
		cancel()
		return
	}

	emit := func(evt Event) error {
		evt.ConversationID = item.ConversationID
		if evt.RunID == "" {
			evt.RunID = item.RunID
		}
		if evt.MessageID == "" {
			evt.MessageID = assistantID
		}
		switch evt.Target {
		case "assistant.text":
			evt.Target = textBlockID
		case "assistant.ui":
			evt.Target = uiBlockID
		case "assistant.parsed":
			evt.Target = parsedBlockID
		}
		_, err := s.store.Emit(evt)
		return err
	}

	err := s.llm.Stream(ctx, StreamRequest{ConversationID: item.ConversationID, Run: running, UserMessage: &Message{ID: item.UserMessageID, Parts: []Part{{Type: "text", Text: item.Prompt}}}, Assistant: assistant, Emit: emit})
	cancel()

	finishedAt := time.Now().UTC()
	switch {
	case errors.Is(err, context.Canceled):
		incomplete := &Message{ID: assistantID, Role: "assistant", Status: "incomplete", RunID: item.RunID, CreatedAt: assistant.CreatedAt}
		_, _ = s.store.Emit(Event{ConversationID: item.ConversationID, RunID: item.RunID, MessageID: assistantID, Type: "message.incomplete", Data: mustJSON(MessageEnvelope{Message: incomplete})})
		_, _ = s.store.Emit(Event{ConversationID: item.ConversationID, RunID: item.RunID, Type: "run.cancelled", Data: mustJSON(RunEnvelope{Run: &Run{ID: item.RunID, ConversationID: item.ConversationID, UserMessageID: item.UserMessageID, AssistantMessageID: assistantID, Status: "cancelled", CreatedAt: running.CreatedAt, UpdatedAt: finishedAt}})})
		s.finishControl(item.RunID, "cancelled")
	case err != nil:
		incomplete := &Message{ID: assistantID, Role: "assistant", Status: "incomplete", RunID: item.RunID, CreatedAt: assistant.CreatedAt}
		_, _ = s.store.Emit(Event{ConversationID: item.ConversationID, RunID: item.RunID, MessageID: assistantID, Type: "message.incomplete", Data: mustJSON(MessageEnvelope{Message: incomplete})})
		_, _ = s.store.Emit(Event{ConversationID: item.ConversationID, RunID: item.RunID, Type: "run.failed", Data: mustJSON(RunEnvelope{Run: &Run{ID: item.RunID, ConversationID: item.ConversationID, UserMessageID: item.UserMessageID, AssistantMessageID: assistantID, Status: "failed", Error: &RunError{Code: "mock_llm_error", Message: err.Error()}, CreatedAt: running.CreatedAt, UpdatedAt: finishedAt}})})
		s.finishControl(item.RunID, "failed")
	default:
		completed := &Message{ID: assistantID, Role: "assistant", Status: "completed", RunID: item.RunID, CreatedAt: assistant.CreatedAt}
		_, _ = s.store.Emit(Event{ConversationID: item.ConversationID, RunID: item.RunID, MessageID: assistantID, Type: "message.completed", Data: mustJSON(MessageEnvelope{Message: completed})})
		_, _ = s.store.Emit(Event{ConversationID: item.ConversationID, RunID: item.RunID, Type: "run.completed", Data: mustJSON(RunEnvelope{Run: &Run{ID: item.RunID, ConversationID: item.ConversationID, UserMessageID: item.UserMessageID, AssistantMessageID: assistantID, Status: "completed", CreatedAt: running.CreatedAt, UpdatedAt: finishedAt}})})
		s.finishControl(item.RunID, "completed")
	}
}

func (s *Service) finishControl(runID, status string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if control, ok := s.controls[runID]; ok {
		control.status = status
		control.cancelFunc = nil
	}
}

func collectPrompt(parts []Part) string {
	var b strings.Builder
	for _, part := range parts {
		if part.Type == "text" {
			if b.Len() > 0 {
				b.WriteString("\n")
			}
			b.WriteString(part.Text)
		}
	}
	return b.String()
}
