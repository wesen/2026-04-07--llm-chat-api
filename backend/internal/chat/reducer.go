package chat

import "encoding/json"

func applyEvent(conv *ConversationSnapshot, evt Event) {
	switch evt.Type {
	case "message.accepted", "message.started", "message.completed", "message.incomplete":
		var payload MessageEnvelope
		if err := json.Unmarshal(evt.Data, &payload); err != nil || payload.Message == nil {
			return
		}
		upsertMessage(conv, payload.Message)
	case "run.queued", "run.started", "run.cancellation_requested", "run.cancelling", "run.cancelled", "run.completed", "run.failed":
		var payload RunEnvelope
		if err := json.Unmarshal(evt.Data, &payload); err != nil || payload.Run == nil {
			return
		}
		upsertRun(conv, payload.Run)
	case "text.delta":
		block := ensureBlock(conv, evt.Target, "text", evt.MessageID, evt.Name)
		var payload TextDelta
		if err := json.Unmarshal(evt.Data, &payload); err == nil {
			block.Text += payload.Text
		}
		ensureMessageHasBlock(conv, evt.MessageID, evt.Target)
		if msg := conv.MessagesByID[evt.MessageID]; msg != nil && msg.Role == "assistant" {
			msg.Status = "streaming"
		}
	case "text.end":
		block := ensureBlock(conv, evt.Target, "text", evt.MessageID, evt.Name)
		block.Done = true
		ensureMessageHasBlock(conv, evt.MessageID, evt.Target)
	case "ui.mount":
		props := decodeObject(evt.Data)
		block := ensureBlock(conv, evt.Target, "ui", evt.MessageID, evt.Name)
		block.Props = deepCopyMap(props)
		ensureMessageHasBlock(conv, evt.MessageID, evt.Target)
	case "ui.patch":
		patch := decodeObject(evt.Data)
		block := ensureBlock(conv, evt.Target, "ui", evt.MessageID, evt.Name)
		if block.Props == nil {
			block.Props = map[string]any{}
		}
		deepMerge(block.Props, patch)
		ensureMessageHasBlock(conv, evt.MessageID, evt.Target)
	case "ui.commit":
		block := ensureBlock(conv, evt.Target, "ui", evt.MessageID, evt.Name)
		block.Committed = true
		ensureMessageHasBlock(conv, evt.MessageID, evt.Target)
	case "parsed.delta":
		patch := decodeObject(evt.Data)
		block := ensureBlock(conv, evt.Target, "parsed", evt.MessageID, evt.Name)
		if block.Props == nil {
			block.Props = map[string]any{}
		}
		deepMerge(block.Props, patch)
		ensureMessageHasBlock(conv, evt.MessageID, evt.Target)
	}

	if evt.Seq > conv.LastSeq {
		conv.LastSeq = evt.Seq
	}
}

func upsertMessage(conv *ConversationSnapshot, msg *Message) {
	if conv.MessagesByID == nil {
		conv.MessagesByID = map[string]*Message{}
	}
	existing, ok := conv.MessagesByID[msg.ID]
	if !ok {
		conv.MessagesByID[msg.ID] = copyMessage(msg)
		conv.MessageOrder = append(conv.MessageOrder, msg.ID)
		return
	}
	if msg.ClientMessageID != "" {
		existing.ClientMessageID = msg.ClientMessageID
	}
	if msg.Role != "" {
		existing.Role = msg.Role
	}
	if len(msg.Parts) > 0 {
		existing.Parts = copyParts(msg.Parts)
	}
	if msg.Status != "" {
		existing.Status = msg.Status
	}
	if msg.RunID != "" {
		existing.RunID = msg.RunID
	}
	if !msg.CreatedAt.IsZero() {
		existing.CreatedAt = msg.CreatedAt
	}
	if len(msg.BlockIDs) > 0 {
		existing.BlockIDs = append([]string{}, msg.BlockIDs...)
	}
}

func upsertRun(conv *ConversationSnapshot, run *Run) {
	if conv.RunsByID == nil {
		conv.RunsByID = map[string]*Run{}
	}
	existing, ok := conv.RunsByID[run.ID]
	if !ok {
		conv.RunsByID[run.ID] = copyRun(run)
		return
	}
	if run.ConversationID != "" {
		existing.ConversationID = run.ConversationID
	}
	if run.UserMessageID != "" {
		existing.UserMessageID = run.UserMessageID
	}
	if run.AssistantMessageID != "" {
		existing.AssistantMessageID = run.AssistantMessageID
	}
	if run.Status != "" {
		existing.Status = run.Status
	}
	if run.Error != nil {
		existing.Error = &RunError{Code: run.Error.Code, Message: run.Error.Message}
	}
	if !run.CreatedAt.IsZero() {
		existing.CreatedAt = run.CreatedAt
	}
	if !run.UpdatedAt.IsZero() {
		existing.UpdatedAt = run.UpdatedAt
	}
}

func ensureBlock(conv *ConversationSnapshot, blockID, kind, messageID, name string) *Block {
	if conv.BlocksByID == nil {
		conv.BlocksByID = map[string]*Block{}
	}
	block, ok := conv.BlocksByID[blockID]
	if !ok {
		block = &Block{ID: blockID, Kind: kind, MessageID: messageID, Name: name, Props: map[string]any{}}
		conv.BlocksByID[blockID] = block
	}
	if block.Kind == "" {
		block.Kind = kind
	}
	if block.MessageID == "" {
		block.MessageID = messageID
	}
	if name != "" && block.Name == "" {
		block.Name = name
	}
	if block.Kind != "ui" && block.Kind != "parsed" && len(block.Props) == 0 {
		block.Props = nil
	}
	return block
}

func ensureMessageHasBlock(conv *ConversationSnapshot, messageID, blockID string) {
	if messageID == "" || blockID == "" {
		return
	}
	msg, ok := conv.MessagesByID[messageID]
	if !ok || msg == nil {
		return
	}
	for _, existing := range msg.BlockIDs {
		if existing == blockID {
			return
		}
	}
	msg.BlockIDs = append(msg.BlockIDs, blockID)
}

func decodeObject(raw json.RawMessage) map[string]any {
	if len(raw) == 0 {
		return map[string]any{}
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil || out == nil {
		return map[string]any{}
	}
	return out
}

func deepMerge(dst, patch map[string]any) {
	for key, patchValue := range patch {
		if patchValue == nil {
			delete(dst, key)
			continue
		}
		patchMap, patchIsMap := patchValue.(map[string]any)
		if !patchIsMap {
			dst[key] = patchValue
			continue
		}
		existingMap, existingIsMap := dst[key].(map[string]any)
		if !existingIsMap {
			dst[key] = deepCopyMap(patchMap)
			continue
		}
		deepMerge(existingMap, patchMap)
	}
}

func deepCopyMap(src map[string]any) map[string]any {
	if src == nil {
		return nil
	}
	out := make(map[string]any, len(src))
	for k, v := range src {
		out[k] = deepCopyValue(v)
	}
	return out
}

func deepCopyValue(v any) any {
	switch value := v.(type) {
	case map[string]any:
		return deepCopyMap(value)
	case []any:
		out := make([]any, len(value))
		for i, item := range value {
			out[i] = deepCopyValue(item)
		}
		return out
	default:
		return value
	}
}

func copyMessage(src *Message) *Message {
	if src == nil {
		return nil
	}
	return &Message{ID: src.ID, ClientMessageID: src.ClientMessageID, Role: src.Role, Parts: copyParts(src.Parts), BlockIDs: append([]string{}, src.BlockIDs...), Status: src.Status, RunID: src.RunID, CreatedAt: src.CreatedAt}
}

func copyRun(src *Run) *Run {
	if src == nil {
		return nil
	}
	var runErr *RunError
	if src.Error != nil {
		runErr = &RunError{Code: src.Error.Code, Message: src.Error.Message}
	}
	return &Run{ID: src.ID, ConversationID: src.ConversationID, UserMessageID: src.UserMessageID, AssistantMessageID: src.AssistantMessageID, Status: src.Status, Error: runErr, CreatedAt: src.CreatedAt, UpdatedAt: src.UpdatedAt}
}

func copyBlock(src *Block) *Block {
	if src == nil {
		return nil
	}
	return &Block{ID: src.ID, Kind: src.Kind, MessageID: src.MessageID, Name: src.Name, Text: src.Text, Props: deepCopyMap(src.Props), Done: src.Done, Committed: src.Committed}
}

func copyParts(src []Part) []Part {
	if src == nil {
		return nil
	}
	out := make([]Part, len(src))
	for i, part := range src {
		out[i] = Part{Type: part.Type, Text: part.Text, Data: deepCopyMap(part.Data)}
	}
	return out
}
