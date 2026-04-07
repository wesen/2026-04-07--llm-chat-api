package chat

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

type MockLLM struct {
	TokenDelay time.Duration
}

func NewMockLLM(tokenDelay time.Duration) *MockLLM {
	if tokenDelay <= 0 {
		tokenDelay = 120 * time.Millisecond
	}
	return &MockLLM{TokenDelay: tokenDelay}
}

func (m *MockLLM) Stream(ctx context.Context, req StreamRequest) error {
	prompt := collectPrompt(req.UserMessage.Parts)
	response := fmt.Sprintf("Mock answer for %q. This stream demonstrates resumable text deltas, progressive UI patches, parsed content events, cancellation handling, and hydration.", prompt)

	uiItems := []map[string]any{}
	followUps := []string{"Ask for a reducer unit test", "Ask for a WebSocket transport", "Ask for persistence beyond memory"}

	if err := req.Emit(Event{Type: "ui.mount", Name: "product-grid@v1", Target: "assistant.ui", ContentType: "application/json", Data: mustJSON(map[string]any{"title": "Progressive UI block", "items": uiItems, "loading": true})}); err != nil {
		return err
	}
	if err := req.Emit(Event{Type: "parsed.delta", Name: "followups@v1", Target: "assistant.parsed", ContentType: "application/merge-patch+json", Data: mustJSON(map[string]any{"title": "Parsed follow-ups", "items": []string{}})}); err != nil {
		return err
	}

	words := strings.Fields(response)
	failAfter := -1
	if strings.Contains(prompt, "[fail]") {
		failAfter = len(words) / 2
	}

	for i, word := range words {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		token := word
		if i < len(words)-1 {
			token += " "
		}
		if err := req.Emit(Event{Type: "text.delta", Name: "markdown", Target: "assistant.text", ContentType: "text/plain", Data: mustJSON(TextDelta{Text: token})}); err != nil {
			return err
		}

		switch i {
		case 2:
			uiItems = append(uiItems, map[string]any{"id": "opt-1", "title": "Streaming text", "subtitle": "Shows token-by-token updates"})
			if err := req.Emit(Event{Type: "ui.patch", Name: "product-grid@v1", Target: "assistant.ui", ContentType: "application/merge-patch+json", Data: mustJSON(map[string]any{"items": uiItems})}); err != nil {
				return err
			}
		case 5:
			uiItems = append(uiItems, map[string]any{"id": "opt-2", "title": "Reducer hydration", "subtitle": "Snapshot plus tail replay"})
			if err := req.Emit(Event{Type: "ui.patch", Name: "product-grid@v1", Target: "assistant.ui", ContentType: "application/merge-patch+json", Data: mustJSON(map[string]any{"items": uiItems})}); err != nil {
				return err
			}
		case 8:
			if err := req.Emit(Event{Type: "parsed.delta", Name: "followups@v1", Target: "assistant.parsed", ContentType: "application/merge-patch+json", Data: mustJSON(map[string]any{"items": followUps[:1]})}); err != nil {
				return err
			}
		case 10:
			uiItems = append(uiItems, map[string]any{"id": "opt-3", "title": "Cross-tab sync", "subtitle": "BroadcastChannel for optimistic state"})
			if err := req.Emit(Event{Type: "ui.patch", Name: "product-grid@v1", Target: "assistant.ui", ContentType: "application/merge-patch+json", Data: mustJSON(map[string]any{"items": uiItems})}); err != nil {
				return err
			}
			if err := req.Emit(Event{Type: "parsed.delta", Name: "followups@v1", Target: "assistant.parsed", ContentType: "application/merge-patch+json", Data: mustJSON(map[string]any{"items": followUps[:2]})}); err != nil {
				return err
			}
		}

		if failAfter >= 0 && i >= failAfter {
			return errors.New("mock LLM forced failure via [fail] token")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(m.TokenDelay):
		}
	}

	if err := req.Emit(Event{Type: "text.end", Name: "markdown", Target: "assistant.text", ContentType: "text/plain", Done: true, Data: mustJSON(map[string]any{"final": true})}); err != nil {
		return err
	}
	if err := req.Emit(Event{Type: "ui.patch", Name: "product-grid@v1", Target: "assistant.ui", ContentType: "application/merge-patch+json", Data: mustJSON(map[string]any{"loading": false})}); err != nil {
		return err
	}
	if err := req.Emit(Event{Type: "ui.commit", Name: "product-grid@v1", Target: "assistant.ui", ContentType: "application/json", Data: mustJSON(map[string]any{"final": true})}); err != nil {
		return err
	}
	if err := req.Emit(Event{Type: "parsed.delta", Name: "followups@v1", Target: "assistant.parsed", ContentType: "application/merge-patch+json", Data: mustJSON(map[string]any{"items": followUps})}); err != nil {
		return err
	}
	return nil
}
