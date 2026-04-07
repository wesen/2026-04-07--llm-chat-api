package chat

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

var ErrConversationNotFound = errors.New("conversation not found")

type subscriber struct {
	id string
	ch chan Event
}

type conversation struct {
	snapshot    *ConversationSnapshot
	events      []Event
	subscribers map[string]*subscriber
}

type Store struct {
	mu            sync.Mutex
	conversations map[string]*conversation
	idSeq         int64
}

type Subscription struct {
	Replay []Event
	C      <-chan Event
	cancel func()
}

func NewStore() *Store {
	return &Store{conversations: map[string]*conversation{}}
}

func (s *Store) nextID(prefix string) string {
	s.idSeq++
	return fmt.Sprintf("%s_%d", prefix, s.idSeq)
}

func (s *Store) NewID(prefix string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.nextID(prefix)
}

func (s *Store) CreateConversation() *ConversationSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := s.nextID("conv")
	conv := &conversation{snapshot: &ConversationSnapshot{ID: id, MessageOrder: []string{}, MessagesByID: map[string]*Message{}, RunsByID: map[string]*Run{}, BlocksByID: map[string]*Block{}}, events: []Event{}, subscribers: map[string]*subscriber{}}
	s.conversations[id] = conv
	return copySnapshot(conv.snapshot)
}

func (s *Store) ConversationSnapshot(conversationID string) (*ConversationSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	conv, ok := s.conversations[conversationID]
	if !ok {
		return nil, ErrConversationNotFound
	}
	return copySnapshot(conv.snapshot), nil
}

func (s *Store) Emit(evt Event) (Event, error) {
	s.mu.Lock()
	conv, ok := s.conversations[evt.ConversationID]
	if !ok {
		s.mu.Unlock()
		return Event{}, ErrConversationNotFound
	}
	evt.Seq = conv.snapshot.LastSeq + 1
	evt.ID = fmt.Sprintf("%d", evt.Seq)
	evt.Time = time.Now().UTC()
	applyEvent(conv.snapshot, evt)
	conv.events = append(conv.events, evt)
	subscribers := make([]*subscriber, 0, len(conv.subscribers))
	for _, sub := range conv.subscribers {
		subscribers = append(subscribers, sub)
	}
	s.mu.Unlock()

	for _, sub := range subscribers {
		select {
		case sub.ch <- evt:
		default:
			s.removeSubscriber(evt.ConversationID, sub.id)
			close(sub.ch)
		}
	}
	return evt, nil
}

func (s *Store) Subscribe(conversationID string, afterSeq int64) (*Subscription, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	conv, ok := s.conversations[conversationID]
	if !ok {
		return nil, ErrConversationNotFound
	}
	subID := s.nextID("sub")
	sub := &subscriber{id: subID, ch: make(chan Event, 256)}
	conv.subscribers[subID] = sub
	replay := make([]Event, 0)
	for _, evt := range conv.events {
		if evt.Seq > afterSeq {
			replay = append(replay, copyEvent(evt))
		}
	}
	return &Subscription{Replay: replay, C: sub.ch, cancel: func() { s.removeSubscriber(conversationID, subID) }}, nil
}

func (s *Store) removeSubscriber(conversationID, subscriberID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	conv, ok := s.conversations[conversationID]
	if !ok {
		return
	}
	delete(conv.subscribers, subscriberID)
}

func (s *Subscription) Cancel() {
	if s == nil || s.cancel == nil {
		return
	}
	s.cancel()
}

func copySnapshot(src *ConversationSnapshot) *ConversationSnapshot {
	if src == nil {
		return nil
	}
	messages := make(map[string]*Message, len(src.MessagesByID))
	for id, msg := range src.MessagesByID {
		messages[id] = copyMessage(msg)
	}
	runs := make(map[string]*Run, len(src.RunsByID))
	for id, run := range src.RunsByID {
		runs[id] = copyRun(run)
	}
	blocks := make(map[string]*Block, len(src.BlocksByID))
	for id, block := range src.BlocksByID {
		blocks[id] = copyBlock(block)
	}
	return &ConversationSnapshot{ID: src.ID, LastSeq: src.LastSeq, MessageOrder: append([]string{}, src.MessageOrder...), MessagesByID: messages, RunsByID: runs, BlocksByID: blocks}
}

func copyEvent(src Event) Event {
	dst := src
	if src.Meta != nil {
		dst.Meta = deepCopyMap(src.Meta)
	}
	if src.Data != nil {
		dst.Data = append([]byte{}, src.Data...)
	}
	return dst
}
