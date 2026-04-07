package chat

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestHydrationSnapshotIncludesAssistantBlocks(t *testing.T) {
	store := NewStore()
	service := NewService(store, NewMockLLM(2*time.Millisecond), Config{WorkerCount: 1})
	conv := service.CreateConversation()

	if _, err := service.SubmitMessage(context.Background(), conv.ID, SubmitMessageRequest{ClientMessageID: "client-1", Parts: []Part{{Type: "text", Text: "show me the progressive UI demo"}}}); err != nil {
		t.Fatalf("SubmitMessage: %v", err)
	}

	snapshot := waitForConversation(t, store, conv.ID, 2*time.Second, func(s *ConversationSnapshot) bool {
		for _, run := range s.RunsByID {
			if run.Status == "completed" {
				return true
			}
		}
		return false
	})

	if len(snapshot.MessageOrder) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(snapshot.MessageOrder))
	}
	assistant := snapshot.MessagesByID[snapshot.MessageOrder[1]]
	if assistant == nil {
		t.Fatalf("assistant message missing")
	}
	if assistant.Status != "completed" {
		t.Fatalf("expected assistant status completed, got %q", assistant.Status)
	}
	if len(assistant.BlockIDs) < 3 {
		t.Fatalf("expected assistant to have at least 3 blocks, got %d", len(assistant.BlockIDs))
	}

	var hasText, hasUI, hasParsed bool
	for _, blockID := range assistant.BlockIDs {
		block := snapshot.BlocksByID[blockID]
		if block == nil {
			t.Fatalf("missing block %s", blockID)
		}
		switch block.Kind {
		case "text":
			hasText = true
			if !strings.Contains(block.Text, "Mock answer") {
				t.Fatalf("unexpected text block content: %q", block.Text)
			}
		case "ui":
			hasUI = true
			if loading, ok := block.Props["loading"].(bool); !ok || loading {
				t.Fatalf("expected ui block loading=false, got %#v", block.Props["loading"])
			}
		case "parsed":
			hasParsed = true
			items, ok := block.Props["items"].([]any)
			if !ok || len(items) == 0 {
				t.Fatalf("expected parsed block items, got %#v", block.Props["items"])
			}
		}
	}
	if !hasText || !hasUI || !hasParsed {
		t.Fatalf("missing blocks: text=%v ui=%v parsed=%v", hasText, hasUI, hasParsed)
	}
}

func TestQueueCancellationWhileQueued(t *testing.T) {
	store := NewStore()
	service := NewService(store, NewMockLLM(10*time.Millisecond), Config{WorkerCount: 1})
	conv := service.CreateConversation()

	first, err := service.SubmitMessage(context.Background(), conv.ID, SubmitMessageRequest{ClientMessageID: "client-first", Parts: []Part{{Type: "text", Text: "first request"}}})
	if err != nil {
		t.Fatalf("submit first: %v", err)
	}
	second, err := service.SubmitMessage(context.Background(), conv.ID, SubmitMessageRequest{ClientMessageID: "client-second", Parts: []Part{{Type: "text", Text: "second request queued"}}})
	if err != nil {
		t.Fatalf("submit second: %v", err)
	}
	if _, err := service.CancelRun(second.RunID); err != nil {
		t.Fatalf("cancel second run: %v", err)
	}

	snapshot := waitForConversation(t, store, conv.ID, 3*time.Second, func(s *ConversationSnapshot) bool {
		firstRun := s.RunsByID[first.RunID]
		secondRun := s.RunsByID[second.RunID]
		return firstRun != nil && secondRun != nil && firstRun.Status == "completed" && secondRun.Status == "cancelled"
	})

	if got := snapshot.RunsByID[second.RunID].Status; got != "cancelled" {
		t.Fatalf("expected second run cancelled, got %q", got)
	}
	if got := snapshot.RunsByID[first.RunID].Status; got != "completed" {
		t.Fatalf("expected first run completed, got %q", got)
	}
}

func waitForConversation(t *testing.T, store *Store, conversationID string, timeout time.Duration, predicate func(*ConversationSnapshot) bool) *ConversationSnapshot {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		snapshot, err := store.ConversationSnapshot(conversationID)
		if err != nil {
			t.Fatalf("ConversationSnapshot: %v", err)
		}
		if predicate(snapshot) {
			return snapshot
		}
		time.Sleep(10 * time.Millisecond)
	}
	snapshot, err := store.ConversationSnapshot(conversationID)
	if err != nil {
		t.Fatalf("ConversationSnapshot: %v", err)
	}
	t.Fatalf("timed out waiting for predicate; final snapshot: %+v", snapshot)
	return nil
}
