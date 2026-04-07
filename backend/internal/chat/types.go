package chat

import (
	"encoding/json"
	"fmt"
	"time"
)

type Part struct {
	Type string         `json:"type"`
	Text string         `json:"text,omitempty"`
	Data map[string]any `json:"data,omitempty"`
}

type Message struct {
	ID              string    `json:"id"`
	ClientMessageID string    `json:"clientMessageId,omitempty"`
	Role            string    `json:"role"`
	Parts           []Part    `json:"parts,omitempty"`
	BlockIDs        []string  `json:"blockIds,omitempty"`
	Status          string    `json:"status"`
	RunID           string    `json:"runId,omitempty"`
	CreatedAt       time.Time `json:"createdAt"`
}

type RunError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type Run struct {
	ID                 string    `json:"id"`
	ConversationID     string    `json:"conversationId"`
	UserMessageID      string    `json:"userMessageId"`
	AssistantMessageID string    `json:"assistantMessageId,omitempty"`
	Status             string    `json:"status"`
	Error              *RunError `json:"error,omitempty"`
	CreatedAt          time.Time `json:"createdAt"`
	UpdatedAt          time.Time `json:"updatedAt"`
}

type Block struct {
	ID        string         `json:"id"`
	Kind      string         `json:"kind"`
	MessageID string         `json:"messageId"`
	Name      string         `json:"name,omitempty"`
	Text      string         `json:"text,omitempty"`
	Props     map[string]any `json:"props,omitempty"`
	Done      bool           `json:"done,omitempty"`
	Committed bool           `json:"committed,omitempty"`
}

type ConversationSnapshot struct {
	ID           string              `json:"id"`
	LastSeq      int64               `json:"lastSeq"`
	MessageOrder []string            `json:"messageOrder"`
	MessagesByID map[string]*Message `json:"messagesById"`
	RunsByID     map[string]*Run     `json:"runsById"`
	BlocksByID   map[string]*Block   `json:"blocksById"`
}

type Event struct {
	ID             string          `json:"id"`
	Seq            int64           `json:"seq"`
	Time           time.Time       `json:"time"`
	ConversationID string          `json:"conversationId"`
	RunID          string          `json:"runId,omitempty"`
	MessageID      string          `json:"messageId,omitempty"`
	Type           string          `json:"type"`
	Name           string          `json:"name,omitempty"`
	Target         string          `json:"target,omitempty"`
	ContentType    string          `json:"contentType,omitempty"`
	Done           bool            `json:"done,omitempty"`
	Meta           map[string]any  `json:"meta,omitempty"`
	Data           json.RawMessage `json:"data,omitempty"`
}

type MessageEnvelope struct {
	Message *Message `json:"message"`
}

type RunEnvelope struct {
	Run *Run `json:"run"`
}

type TextDelta struct {
	Text string `json:"text"`
}

func mustJSON(v any) json.RawMessage {
	if v == nil {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		panic(fmt.Errorf("marshal event payload: %w", err))
	}
	return b
}
