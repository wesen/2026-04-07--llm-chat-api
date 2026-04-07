---
title: LLM Chat API Reference Implementation - Comprehensive Design Analysis
doc-type: design-doc
status: active
intent: onboarding-guide
topics:
  - architecture
  - api-design
  - event-log
  - streaming
  - frontend
  - backend
  - go
  - typescript
  - react
  - redux
owners: []
created: 2026-04-07
modified: 2026-04-07
---

# LLM Chat API Reference Implementation: Comprehensive Design Analysis

---

## Table of Contents

1. [Executive Summary](#1-executive-summary)
2. [System Overview](#2-system-overview)
3. [Problem Statement and Motivation](#3-problem-statement-and-motivation)
4. [Architecture Overview](#4-architecture-overview)
5. [Backend Architecture: Deep Dive](#5-backend-architecture-deep-dive)
6. [Frontend Architecture: Deep Dive](#6-frontend-architecture-deep-dive)
7. [Event System: The Heart of the Architecture](#7-event-system-the-heart-of-the-architecture)
8. [Streaming Protocols: SSE vs WebSocket](#8-streaming-protocols-sse-vs-websocket)
9. [State Management and Hydration](#9-state-management-and-hydration)
10. [Concurrency and Cancellation](#10-concurrency-and-cancellation)
11. [Cross-Tab Synchronization](#11-cross-tab-synchronization)
12. [API Reference](#12-api-reference)
13. [Key File Reference](#13-key-file-reference)
14. [Implementation Phases and Future Work](#14-implementation-phases-and-future-work)
15. [Testing Strategy](#15-testing-strategy)
16. [Risks, Tradeoffs, and Open Questions](#16-risks-tradeoffs-and-open-questions)

---

## 1. Executive Summary

This document provides a comprehensive technical analysis of the LLM Chat API reference implementation, a small but complete system that demonstrates modern patterns for building conversational AI interfaces. The system showcases several important architectural concepts:

- **Event-driven architecture** using an ordered, monotonic event log as the source of truth
- **Reducer-based state management** on both backend and frontend, ensuring consistent state transitions
- **Dual streaming transports** supporting both Server-Sent Events (SSE) and WebSocket protocols
- **Resumable streams** via sequence-number-based cursor pagination
- **Optimistic UI updates** with server echo reconciliation
- **Cross-tab synchronization** via the BroadcastChannel API

This is a reference implementation—its purpose is to demonstrate these patterns clearly rather than to be production-ready. The README describes it as a "small reference implementation of the event-log chat design."

---

## 2. System Overview

The LLM Chat API is a two-process system:

### 2.1 Process Architecture

```
┌─────────────────────────────────────────────────────────────────┐
│                        BROWSER (Frontend)                        │
│  ┌──────────┐    ┌──────────┐    ┌──────────┐    ┌────────────┐ │
│  │   App    │───▶│ Redux    │───▶│Transport │───▶│  SSE/WS    │ │
│  │  (React) │◀───│  Store   │◀───│  Layer   │◀───│  Stream    │ │
│  └──────────┘    └──────────┘    └──────────┘    └────────────┘ │
│                      │                                    │       │
│                      │ BroadcastChannel                   │       │
│                      │ (cross-tab sync)                   │       │
└──────────────────────│────────────────────────────────────│───────┘
                       │                                    │
                       ▼                                    ▼
┌─────────────────────────────────────────────────────────────────┐
│                    GO SERVER (Backend)                          │
│  ┌──────────┐    ┌──────────┐    ┌──────────┐    ┌───────────┐  │
│  │ HTTP/RPC │───▶│ Service  │───▶│  Worker  │───▶│  Mock LLM │  │
│  │ Handlers │◀───│  Layer   │◀───│  Pool    │◀───│  Stream   │  │
│  └──────────┘    └──────────┘    └──────────┘    └───────────┘  │
│                      │                                        │
│                      ▼                                        │
│               ┌────────────┐    ┌────────────┐               │
│               │   Store    │◀──▶│  Event Log │               │
│               │  (Snapshot)│───▶│  (Events)  │               │
│               └────────────┘    └────────────┘               │
└─────────────────────────────────────────────────────────────────┘
```

### 2.2 Technology Stack

| Layer | Technology | Purpose |
|-------|-----------|---------|
| Backend Language | Go 1.23 | Server implementation |
| Frontend Language | TypeScript | Type-safe frontend |
| Frontend Framework | React 18 | UI components |
| State Management | Redux Toolkit | Normalized state container |
| Build Tool | Vite | Frontend development and bundling |
| HTTP Library | Go standard `net/http` | REST API endpoints |
| SSE Transport | Custom Go implementation | Server-to-client streaming |
| WebSocket Transport | Custom Go implementation | Alternative streaming protocol |

### 2.3 Repository Structure

```
llm-chat-api/
├── backend/
│   ├── cmd/server/main.go           # Entry point
│   └── internal/chat/
│       ├── types.go                 # Domain types (Message, Run, Block, Event, etc.)
│       ├── store.go                 # In-memory event store and subscription system
│       ├── service.go                # Business logic, worker pool, message submission
│       ├── reducer.go               # Pure functions to apply events to snapshots
│       ├── http.go                  # HTTP handlers and routing
│       ├── sse.go                   # Server-Sent Events streaming
│       ├── websocket.go             # WebSocket protocol implementation
│       ├── mockllm.go               # Mock LLM that emits demo events
│       └── service_test.go         # Go tests for hydration and cancellation
├── frontend/
│   ├── src/
│   │   ├── main.tsx                # React entry point
│   │   ├── App.tsx                 # Main application component
│   │   ├── app/store.ts            # Redux store configuration
│   │   └── chat/
│   │       ├── types.ts            # TypeScript domain types
│   │       ├── api.ts              # REST API client functions
│   │       ├── chatSlice.ts        # Redux reducer and actions
│   │       ├── useConversation.ts # React hook for conversation management
│   │       ├── sse.ts              # SSE transport client
│   │       └── websocket.ts       # WebSocket transport client
│   ├── package.json
│   └── vite.config.ts
└── README.md
```

---

## 3. Problem Statement and Motivation

### 3.1 The Challenge of Real-Time Chat Interfaces

Building a responsive chat interface for large language models presents several challenges that traditional request-response web architectures don't adequately address:

1. **Long-running operations**: An LLM response can take many seconds or minutes to generate. Users expect immediate feedback, not a spinner while waiting.

2. **Streaming output**: LLMs output tokens incrementally. The interface must render these tokens as they arrive, updating progressively.

3. **Rich content rendering**: Beyond plain text, LLMs can emit structured content (UI components, code blocks, parsed data) that requires special handling.

4. **Connection resilience**: Network connections drop. The system must handle reconnection gracefully, resuming from where the stream left off.

5. **Multi-device consistency**: A user might have the chat open in multiple tabs. Changes in one tab should appear in others.

6. **User cancellation**: Users may want to stop a running response mid-stream.

### 3.2 The Event Log Solution

The LLM Chat API addresses these challenges by treating the conversation as an **event log**—an append-only sequence of events that fully describes the conversation's evolution. This approach offers several advantages:

- **Auditability**: Every change is recorded as an event with a timestamp
- **Replayability**: Any client can reconstruct the conversation state by replaying events
- **Resumability**: Clients can resume from any sequence number
- **Consistency**: A single source of truth simplifies reasoning about state
- **Extensibility**: New event types can be added without changing existing code

---

## 4. Architecture Overview

### 4.1 Core Design Principles

The architecture follows several key principles:

1. **Event sourcing**: The backend maintains an event log as the source of truth. Any point-in-time state can be reconstructed by replaying events up to a given sequence number.

2. **Reducer pattern**: Both backend and frontend use pure reducer functions to transform state based on events. This makes the system predictable and testable.

3. **Optimistic updates**: The frontend immediately shows user actions (like sending a message) before the server confirms them, providing responsive feedback.

4. **Transport independence**: The streaming mechanism (SSE or WebSocket) is swappable. The business logic is agnostic to how events are delivered.

5. **Separation of concerns**: Event production (LLM streaming), event storage (store), and event delivery (transports) are separate components.

### 4.2 Data Flow

The complete data flow for a user sending a message and receiving a streaming response:

```
1. User types message → Frontend creates optimistic message with 'pending' status
2. Frontend sends POST /v1/chat/conversations/:id/messages
3. Backend creates Message + Run, emits message.accepted + run.queued events
4. Backend enqueues work item to worker pool
5. Backend returns 202 Accepted with { conversationId, runId, messageId }
6. Worker picks up work item, emits run.started + message.started
7. Worker calls LLM.Stream() with callback
8. LLM emits text.delta events (token by token)
9. Frontend receives events via SSE/WS
10. Frontend reducer applies events, updating UI progressively
11. LLM finishes, emits run.completed + message.completed
12. Frontend reducer marks message as 'completed'
```

---

## 5. Backend Architecture: Deep Dive

### 5.1 The Store (`store.go`)

The Store is the heart of the backend's data layer. It manages:

- **Conversations**: Each conversation has a snapshot and an event log
- **Sequential IDs**: Monotonically increasing IDs prefixed by type (`msg_1`, `run_2`, `conv_3`)
- **Subscriptions**: Clients can subscribe to real-time event delivery

**Key Data Structures:**

```go
type Store struct {
    mu            sync.Mutex                    // Guards all state
    conversations map[string]*conversation     // conversation ID → conversation
    idSeq         int64                         // Global ID sequence counter
}

type conversation struct {
    snapshot    *ConversationSnapshot          // Current derived state
    events      []Event                         // Complete event log
    subscribers map[string]*subscriber          // Active subscriptions
}

type ConversationSnapshot struct {
    ID           string              `json:"id"`
    LastSeq      int64               `json:"lastSeq"`        // Highest sequence number seen
    MessageOrder []string            `json:"messageOrder"`  // Ordered message IDs
    MessagesByID map[string]*Message `json:"messagesById"`
    RunsByID     map[string]*Run     `json:"runsById"`
    BlocksByID   map[string]*Block   `json:"blocksById"`
}
```

**Event Emission:**

```go
func (s *Store) Emit(evt Event) (Event, error) {
    s.mu.Lock()
    // 1. Assign sequence number (monotonically increasing)
    evt.Seq = conv.snapshot.LastSeq + 1
    evt.ID = fmt.Sprintf("%d", evt.Seq)
    evt.Time = time.Now().UTC()
    
    // 2. Apply event to snapshot (derive state)
    applyEvent(conv.snapshot, evt)
    
    // 3. Append to event log
    conv.events = append(conv.events, evt)
    
    // 4. Collect subscribers
    subscribers := make([]*subscriber, 0, len(conv.subscribers))
    for _, sub := range conv.subscribers {
        subscribers = append(subscribers, sub)
    }
    s.mu.Unlock()
    
    // 5. Fan out to subscribers (outside lock to avoid deadlocks)
    for _, sub := range subscribers {
        select {
        case sub.ch <- evt:  // Non-blocking send
        default:              // Channel full, remove subscriber
            s.removeSubscriber(evt.ConversationID, sub.id)
            close(sub.ch)
        }
    }
    
    return evt, nil
}
```

**Subscription System:**

```go
func (s *Store) Subscribe(conversationID string, afterSeq int64) (*Subscription, error) {
    // Returns events AFTER the given sequence number
    // Also replays existing events since afterSeq
    replay := make([]Event, 0)
    for _, evt := range conv.events {
        if evt.Seq > afterSeq {
            replay = append(replay, copyEvent(evt))
        }
    }
    return &Subscription{
        Replay: replay,    // Events to replay immediately
        C: sub.ch,         // Channel for live events
        cancel: func() { s.removeSubscriber(conversationID, subID) },
    }, nil
}
```

This subscription model is powerful: when a client connects, they immediately receive all events since their last known sequence number, and then continue receiving live events.

### 5.2 The Service Layer (`service.go`)

The Service orchestrates the business logic:

- **Message Submission**: Creates user messages and runs, enqueues work
- **Run Cancellation**: Handles user-initiated cancellation at various stages
- **Worker Pool**: Processes LLM streaming requests concurrently

**Worker Pool Pattern:**

```go
type Service struct {
    store    *Store
    llm      LLM                           // LLM interface (mock or real)
    queue    chan workItem                 // Work queue (buffered 128)
    controls map[string]*runControl        // Run state tracking
    mu       sync.Mutex
}

func NewService(store *Store, llm LLM, cfg Config) *Service {
    svc := &Service{...}
    for i := 0; i < cfg.WorkerCount; i++ {
        go svc.worker()  // Start N goroutines
    }
    return svc
}

func (s *Service) worker() {
    for item := range s.queue {  // Blocks when queue empty
        s.process(item)          // Processes one item at a time
    }
}
```

**Message Submission Flow:**

```go
func (s *Service) SubmitMessage(ctx context.Context, conversationID string, 
    req SubmitMessageRequest) (*SubmitMessageResponse, error) {
    
    // 1. Validate conversation exists
    if _, err := s.store.ConversationSnapshot(conversationID); err != nil {
        return nil, err
    }
    
    // 2. Generate IDs
    messageID := s.store.NewID("msg")
    runID := s.store.NewID("run")
    
    // 3. Create message and run objects
    msg := &Message{ID: messageID, Role: "user", Status: "sent", ...}
    run := &Run{ID: runID, Status: "queued", ...}
    
    // 4. Emit initial events (visible to subscribers immediately)
    s.store.Emit(Event{Type: "message.accepted", ...})
    s.store.Emit(Event{Type: "run.queued", ...})
    
    // 5. Enqueue for processing
    item := workItem{ConversationID: conversationID, RunID: runID, ...}
    s.queue <- item  // Non-blocking if queue not full
    
    return &SubmitMessageResponse{ConversationID, RunID, MessageID}, nil
}
```

**Cancellation States:**

The system handles cancellation at multiple stages:

| Status | Meaning | Cancellation Action |
|--------|---------|---------------------|
| `queued` | Waiting in queue | Mark `cancelled`, skip processing |
| `running` | Worker actively streaming | Call `context.CancelFunc()` |
| `cancelling` | Cancel requested, processing cleanup | Wait for worker to acknowledge |
| `cancelled/completed/failed` | Terminal state | Return current state |

```go
func (s *Service) CancelRun(runID string) (*Run, error) {
    s.mu.Lock()
    control, ok := s.controls[runID]
    // ...
    switch status {
    case "queued":
        control.status = "cancelled"  // Will be checked before processing
    case "running":
        control.status = "cancelling"
        cancelFunc := control.cancelFunc  // Call outside lock
    }
    s.mu.Unlock()
    
    if status == "queued" {
        // Emit cancelled event immediately
        s.store.Emit(Event{Type: "run.cancelled", ...})
        return cancelledRun, nil
    }
    
    if cancelFunc != nil {
        cancelFunc()  // Signal LLM to stop
    }
    // Worker will emit run.cancelled after cleanup
}
```

### 5.3 The Reducer (`reducer.go`)

The reducer is a set of pure functions that transform a `ConversationSnapshot` based on an `Event`. This is the same pattern as Redux but implemented in Go for the backend.

**Event Type Handling:**

```go
func applyEvent(conv *ConversationSnapshot, evt Event) {
    switch evt.Type {
    // Message lifecycle events
    case "message.accepted", "message.started", 
         "message.completed", "message.incomplete":
        var payload MessageEnvelope
        json.Unmarshal(evt.Data, &payload)
        upsertMessage(conv, payload.Message)
    
    // Run lifecycle events
    case "run.queued", "run.started", 
         "run.cancellation_requested", "run.cancelling",
         "run.cancelled", "run.completed", "run.failed":
        var payload RunEnvelope
        json.Unmarshal(evt.Data, &payload)
        upsertRun(conv, payload.Run)
    
    // Text streaming (incremental)
    case "text.delta":
        block := ensureBlock(conv, evt.Target, "text", ...)
        var payload TextDelta
        json.Unmarshal(evt.Data, &payload)
        block.Text += payload.Text  // Append text
    
    case "text.end":
        block := ensureBlock(...)
        block.Done = true
    
    // UI components (structured patches)
    case "ui.mount":
        block := ensureBlock(...)
        block.Props = decodeObject(evt.Data)
    
    case "ui.patch":
        block := ensureBlock(...)
        deepMerge(block.Props, decodeObject(evt.Data))
    
    case "ui.commit":
        block := ensureBlock(...)
        block.Committed = true
    
    // Parsed content (e.g., follow-up suggestions)
    case "parsed.delta":
        block := ensureBlock(...)
        deepMerge(block.Props, decodeObject(evt.Data))
    }
    
    // Always update sequence number
    if evt.Seq > conv.LastSeq {
        conv.LastSeq = evt.Seq
    }
}
```

**Key Insight**: The reducer doesn't modify the event log—it only updates the derived snapshot. This separation allows the snapshot to be reconstructed from events at any time.

### 5.4 HTTP Layer (`http.go`)

The HTTP server is built with Go's standard library, using `http.ServeMux` for routing:

```go
func (s *Server) routes() {
    s.mux.HandleFunc("GET /healthz", s.handleHealthz)
    s.mux.HandleFunc("POST /v1/chat/conversations", s.handleCreateConversation)
    s.mux.HandleFunc("GET /v1/chat/conversations/{conversationId}", s.handleGetConversation)
    s.mux.HandleFunc("GET /v1/chat/conversations/{conversationId}/events", s.handleConversationEventsSSE)
    s.mux.HandleFunc("GET /v1/chat/conversations/{conversationId}/ws", s.handleConversationEventsWS)
    s.mux.HandleFunc("POST /v1/chat/conversations/{conversationId}/messages", s.handlePostMessage)
    s.mux.HandleFunc("POST /v1/chat/runs/{runId}/cancel", s.handleCancelRun)
}
```

**Middleware Stack:**

```go
func NewServer(service *Service, staticDir string) http.Handler {
    srv := &Server{...}
    srv.routes()
    return corsMiddleware(loggingMiddleware(srv.mux))
}
```

The middleware order is important:
1. **CORS** is applied first (sets CORS headers for all responses)
2. **Logging** wraps the final handler (logs method, path, duration)

### 5.5 SSE Streaming (`sse.go`)

Server-Sent Events is a standard HTTP-based streaming protocol:

**Event Format:**

```
id: 42
event: chat.event
data: {"seq":42,"type":"text.delta","data":{"text":"Hello"}}

id: 43
event: chat.event
data: {"seq":43,"type":"text.delta","data":{"text":" World"}}
```

**Key Implementation Details:**

```go
func streamSSE(w http.ResponseWriter, r *http.Request, sub *Subscription, closeAfter int) error {
    // 1. Set headers for SSE
    headers := w.Header()
    headers.Set("Content-Type", "text/event-stream")
    headers.Set("Cache-Control", "no-cache")
    headers.Set("Connection", "keep-alive")
    headers.Set("X-Accel-Buffering", "no")  // Disable nginx buffering
    
    // 2. Send initial comment (activates chunked transfer)
    fmt.Fprint(w, ": ok\n\n")
    flusher.Flush()
    
    // 3. Replay events since afterSeq
    for _, evt := range sub.Replay {
        send(evt)
    }
    
    // 4. Send heartbeats every 20 seconds
    heartbeat := time.NewTicker(20 * time.Second)
    for {
        select {
        case <-r.Context().Done():
            return r.Context().Err()
        case <-heartbeat.C:
            fmt.Fprint(w, ": ping\n\n")  // Keep-alive
            flusher.Flush()
        case evt, ok := <-sub.C:
            if !ok { return nil }
            send(evt)
        }
    }
}
```

**Cursor Extraction:**

```go
func parseAfterSeq(r *http.Request) int64 {
    // Try query parameter first
    if raw := r.URL.Query().Get("after_seq"); raw != "" {
        if seq, err := strconv.ParseInt(raw, 10, 64); err == nil {
            return seq
        }
    }
    // Fall back to SSE Last-Event-ID header
    if raw := r.Header.Get("Last-Event-ID"); raw != "" {
        if seq, err := strconv.ParseInt(raw, 10, 64); err == nil {
            return seq
        }
    }
    return 0
}
```

### 5.6 WebSocket Streaming (`websocket.go`)

WebSocket provides bidirectional, lower-latency communication than SSE:

**Upgrade Process:**

```go
func upgradeWebSocket(w http.ResponseWriter, r *http.Request) (net.Conn, *bufio.ReadWriter, error) {
    // 1. Validate upgrade headers
    if !headerContainsToken(r.Header, "Connection", "Upgrade") ||
       !headerContainsToken(r.Header, "Upgrade", "websocket") {
        return nil, nil, fmt.Errorf("websocket upgrade headers missing")
    }
    
    // 2. Hijack the connection
    hijacker, ok := w.(http.Hijacker)
    conn, rw, err := hijacker.Hijack()
    
    // 3. Send 101 Switching Protocols response
    key := r.Header.Get("Sec-WebSocket-Key")
    accept := websocketAccept(key)
    response := fmt.Sprintf(
        "HTTP/1.1 101 Switching Protocols\r\n"+
        "Upgrade: websocket\r\n"+
        "Connection: Upgrade\r\n"+
        "Sec-WebSocket-Accept: %s\r\n\r\n", accept)
    rw.WriteString(response)
    rw.Flush()
    
    return conn, rw, nil
}
```

**Frame Format (simplified):**

```go
func writeWebSocketFrame(w *bufio.ReadWriter, opcode byte, payload []byte) error {
    w.WriteByte(byte(0x80) | opcode)  // FIN bit + opcode
    // Write length (1, 2, or 8 bytes depending on size)
    // Write payload
}
```

- Opcode `0x1` = text frame
- Opcode `0x8` = close frame

### 5.7 Mock LLM (`mockllm.go`)

The MockLLM simulates an LLM response for testing and demos:

```go
func (m *MockLLM) Stream(ctx context.Context, req StreamRequest) error {
    prompt := collectPrompt(req.UserMessage.Parts)
    response := fmt.Sprintf("Mock answer for %q...", prompt)
    
    // Emit demo events demonstrating all features:
    // 1. Mount UI component
    req.Emit(Event{Type: "ui.mount", Name: "product-grid@v1", Target: "assistant.ui", ...})
    
    // 2. Stream text token by token
    for i, word := range words {
        select {
        case <-ctx.Done(): return ctx.Err()  // Handle cancellation
        default:
        }
        req.Emit(Event{Type: "text.delta", Target: "assistant.text", ...})
        time.Sleep(m.TokenDelay)  // Simulate token delay
    }
    
    // 3. Patch UI progressively
    if i == 2 { req.Emit(Event{Type: "ui.patch", ...}) }
    
    // 4. Commit UI when done
    req.Emit(Event{Type: "ui.commit", ...})
}
```

**Demo Behaviors:**

- Include `[fail]` in prompt to trigger mock error
- Responses include text, UI blocks, and parsed content
- Emits follow-up suggestions via `parsed.delta`

---

## 6. Frontend Architecture: Deep Dive

### 6.1 Redux Store (`app/store.ts`)

The frontend uses Redux Toolkit for global state management:

```typescript
export const store = configureStore({
  reducer: {
    chat: chatReducer,  // Combined with other reducers in real apps
  },
});

export type RootState = ReturnType<typeof store.getState>;
export type AppDispatch = typeof store.dispatch;

// Typed hooks for TypeScript safety
export const useAppDispatch = () => useDispatch<AppDispatch>();
export const useAppSelector: TypedUseSelectorHook<RootState> = useSelector;
export const useAppStore = () => useStore<typeof store>();
```

### 6.2 State Shape (`types.ts`)

```typescript
export interface ChatState {
  conversations: Record<string, ConversationState>;  // Normalized by conversation ID
  transport: Record<string, TransportState>;
}

export interface ConversationState {
  id: string;
  lastSeq: number;                        // Highest sequence seen
  messageOrder: string[];                  // Ordered message IDs
  messagesById: Record<string, MessageState>;
  runsById: Record<string, RunState>;
  blocksById: Record<string, BlockState>;
  optimisticByClientMessageId: Record<string, string>;  // Map client IDs to server IDs
}
```

### 6.3 Chat Slice (`chatSlice.ts`)

The chat slice manages all conversation state using Redux Toolkit:

**Actions:**

```typescript
export const chatSlice = createSlice({
  name: 'chat',
  initialState,
  reducers: {
    // Hydrate from snapshot (initial load or tab switch)
    hydrateConversation(state, action: PayloadAction<ConversationSnapshot>) {
      const snapshot = action.payload;
      state.conversations[snapshot.id] = {
        ...deepClone(snapshot),
        // Preserve optimistic messages during hydration
        optimisticByClientMessageId: 
          state.conversations[snapshot.id]?.optimisticByClientMessageId ?? {}
      };
      ensureTransport(state, snapshot.id);
    },
    
    // Add optimistic message (before server confirmation)
    addOptimisticMessage(state, action) {
      const { conversationId, message } = action.payload;
      conversation.messagesById[message.id] = deepClone(message);
      // Track mapping: clientMessageId → optimistic message ID
      if (message.clientMessageId) {
        conversation.optimisticByClientMessageId[message.clientMessageId] = message.id;
      }
    },
    
    // Mark optimistic message as failed (server rejected it)
    markOptimisticMessageFailed(state, action) {
      const { conversationId, clientMessageId } = action.payload;
      const messageId = conversation.optimisticByClientMessageId[clientMessageId];
      const message = conversation.messagesById[messageId];
      if (message) {
        message.status = 'failed';
      }
    },
    
    // Apply incoming event (from SSE/WS stream)
    receiveEvent(state, action) {
      const { conversationId, event } = action.payload;
      // ... event handling by type (see below)
    },
  },
});
```

**Event Handling (matching backend reducer):**

```typescript
receiveEvent(state, action) {
  const { conversationId, event } = action.payload;
  const conversation = ensureConversation(state, conversationId);
  
  if (event.seq <= conversation.lastSeq) {
    return;  // Ignore outdated events
  }
  conversation.lastSeq = event.seq;
  
  switch (event.type) {
    // Message lifecycle
    case 'message.accepted':
    case 'message.started':
    case 'message.completed':
    case 'message.incomplete':
      mergeMessage(conversation, event.data.message);
      break;
    
    // Run lifecycle
    case 'run.queued':
    case 'run.started':
    case 'run.completed':
    case 'run.failed':
    case 'run.cancelled':
      mergeRun(conversation, event.data.run);
      break;
    
    // Text streaming
    case 'text.delta':
      const delta = event.data;
      const block = ensureBlock(conversation, event.target, 'text', ...);
      block.text = `${block.text ?? ''}${delta.text}`;
      break;
    
    case 'text.end':
      block.done = true;
      break;
    
    // UI components
    case 'ui.mount':
      block.props = deepClone(event.data);
      break;
    
    case 'ui.patch':
      deepMerge(block.props, event.data);
      break;
    
    case 'ui.commit':
      block.committed = true;
      break;
    
    // Parsed content
    case 'parsed.delta':
      deepMerge(block.props, event.data);
      break;
  }
}
```

### 6.4 Optimistic Updates Pattern

The optimistic update pattern provides immediate feedback:

**Sending a Message:**

```typescript
async sendMessage(text: string) {
  // 1. Create optimistic message with pending status
  const clientMessageId = crypto.randomUUID();
  const optimistic = {
    id: `optimistic:${clientMessageId}`,  // Temporary ID
    clientMessageId,
    role: 'user',
    parts: [{ type: 'text', text }],
    status: 'pending',  // Visual indicator
    createdAt: new Date().toISOString(),
  };
  
  // 2. Add to Redux store immediately
  dispatch(addOptimisticMessage({ conversationId, message: optimistic }));
  
  // 3. Broadcast to other tabs
  broadcastRef.current?.postMessage({
    kind: 'optimistic-message',
    sourceTabId: tabIdRef.current,
    conversationId,
    message: optimistic
  });
  
  // 4. Send to server
  try {
    await postMessage(baseUrl, conversationId, clientMessageId, parts);
    // If successful, server will emit message.accepted
    // which will update the message ID and status
  } catch (error) {
    // 5. Mark as failed if server rejects
    dispatch(markOptimisticMessageFailed({ conversationId, clientMessageId }));
    throw error;
  }
}
```

**Reconciliation:**

When `message.accepted` arrives from the server, the reducer:

```typescript
function mergeMessage(conversation, incoming) {
  // Check if this is a server response to an optimistic message
  if (incoming.clientMessageId) {
    const optimisticId = conversation.optimisticByClientMessageId[incoming.clientMessageId];
    if (optimisticId && optimisticId !== incoming.id) {
      // Replace optimistic with real message
      const oldMessage = conversation.messagesById[optimisticId];
      if (oldMessage) {
        delete conversation.messagesById[optimisticId];
        // Update messageOrder to use new ID
        conversation.messageOrder = conversation.messageOrder.map(
          id => id === optimisticId ? incoming.id : id
        );
      }
      delete conversation.optimisticByClientMessageId[incoming.clientMessageId];
    }
  }
  // ... update message fields
}
```

### 6.5 Conversation Hook (`useConversation.ts`)

The `useConversation` hook ties everything together:

```typescript
export function useConversation(baseUrl, conversationId, mode) {
  const dispatch = useAppDispatch();
  const conversation = useAppSelector(state => state.chat.conversations[conversationId]);
  const transport = useAppSelector(state => state.chat.transport[conversationId]);
  
  // ─────────────────────────────────────────────────────────────
  // Effect 1: Cross-tab sync via BroadcastChannel
  // ─────────────────────────────────────────────────────────────
  useEffect(() => {
    const channel = new BroadcastChannel(`llm-chat-reference:${conversationId}`);
    channel.onmessage = (message) => {
      const payload = message.data;
      if (payload.sourceTabId === tabIdRef.current) return;  // Ignore own messages
      
      if (payload.kind === 'optimistic-message') {
        dispatch(addOptimisticMessage(payload));
      }
      if (payload.kind === 'server-event') {
        dispatch(receiveEvent(payload));
      }
    };
    return () => channel.close();
  }, [conversationId]);
  
  // ─────────────────────────────────────────────────────────────
  // Effect 2: Hydration (load initial state from snapshot)
  // ─────────────────────────────────────────────────────────────
  useEffect(() => {
    setHydrated(false);
    dispatch(setTransportState({ conversationId, status: 'connecting' }));
    
    getConversation(baseUrl, conversationId)
      .then(({ conversation }) => {
        dispatch(hydrateConversation(conversation));
        setHydrated(true);
      })
      .catch(error => {
        dispatch(setTransportState({ conversationId, status: 'disconnected', error }));
      });
  }, [baseUrl, conversationId]);
  
  // ─────────────────────────────────────────────────────────────
  // Effect 3: Event stream (SSE or WebSocket)
  // ─────────────────────────────────────────────────────────────
  useEffect(() => {
    if (!hydrated) return;
    
    async function loop() {
      let retryCount = 0;
      while (!cancelled) {
        try {
          const afterSeq = conversation.lastSeq ?? 0;  // Resume from here
          dispatch(setTransportState({ status: 'connecting' }));
          
          await streamFn({ baseUrl, conversationId, afterSeq, signal, onEvent });
          // If stream ends without abort, it's an error
          throw new Error('Stream ended');
        } catch (error) {
          if (signal.aborted) break;
          retryCount++;
          dispatch(setTransportState({ status: 'reconnecting', retryCount }));
          await sleep(Math.min(3000, 250 * 2 ** (retryCount - 1)));  // Exponential backoff
        }
      }
    }
    loop();
    
    return () => {
      cancelled = true;
      abortController.abort();
    };
  }, [hydrated]);  // Reconnect when hydrated changes
}
```

---

## 7. Event System: The Heart of the Architecture

### 7.1 Event Schema

```typescript
interface EventEnvelope {
  id: string;              // "42" (same as seq)
  seq: number;             // Monotonic sequence: 1, 2, 3, ...
  time: string;            // ISO 8601 timestamp
  conversationId: string;  // Conversation this event belongs to
  runId?: string;          // Run that generated this event
  messageId?: string;     // Message this event relates to
  type: string;           // Event type (see below)
  name?: string;          // Named component (e.g., "markdown", "product-grid@v1")
  target?: string;        // Block ID (derived from name during processing)
  contentType?: string;   // MIME type hint
  done?: boolean;         // Terminal marker
  meta?: Record<string, unknown>;  // Metadata
  data?: unknown;         // Event-specific payload
}
```

### 7.2 Event Types Reference

| Category | Type | Description | Payload |
|----------|------|-------------|---------|
| **Messages** | `message.accepted` | User message queued for processing | `Message` |
| | `message.started` | Assistant message generation started | `Message` |
| | `message.completed` | Assistant message fully generated | `Message` |
| | `message.incomplete` | Assistant message was truncated (cancel/fail) | `Message` |
| **Runs** | `run.queued` | Run waiting in queue | `Run` |
| | `run.started` | Worker picked up run | `Run` |
| | `run.cancelling` | Cancellation requested | `Run` |
| | `run.cancelled` | Run cancelled (by user) | `Run` |
| | `run.completed` | Run finished successfully | `Run` |
| | `run.failed` | Run failed with error | `Run` |
| **Text** | `text.delta` | Token chunk received | `{ text: string }` |
| | `text.end` | Text stream finished | (empty) |
| **UI** | `ui.mount` | UI component created | props object |
| | `ui.patch` | UI props updated | merge patch |
| | `ui.commit` | UI component finalized | (empty) |
| **Parsed** | `parsed.delta` | Parsed structured content | props object |

### 7.3 Event Flow Diagram

```
User sends message
        │
        ▼
┌───────────────────┐
│ message.accepted  │ (User message confirmed)
└───────────────────┘
        │
        ▼
┌───────────────────┐
│    run.queued     │ (Run created, waiting)
└───────────────────┘
        │
        ▼
   Worker picks up
        │
        ▼
┌───────────────────┐
│   run.started     │ (Processing begins)
│ message.started   │ (Assistant message created)
└───────────────────┘
        │
        ├──► text.delta ─► text.delta ─► text.delta ─► ... (streaming text)
        │
        ├──► ui.mount ─► ui.patch ─► ui.patch ─► ... (progressive UI)
        │
        └──► parsed.delta ─► parsed.delta ─► ... (parsed content)
        │
        ▼
┌───────────────────┐
│  run.completed    │ (Success path)
│ message.completed │
└───────────────────┘
```

### 7.4 Cancellation Flow

```
User clicks Cancel
        │
        ▼
┌────────────────────────────┐
│ POST /v1/chat/runs/:id/cancel │
└────────────────────────────┘
        │
        ▼
   ┌────┴────┐
   │         │
   ▼         ▼
 queued?   running?
   │         │
   ▼         ▼
┌────────┐ ┌────────────────────────────┐
│ emit    │ │ 1. emit run.cancelling     │
│run.canc │ │ 2. call context.Cancel()  │
│ elled   │ │ 3. Worker sees ctx.Done()  │
└────────┘ │ 4. emit message.incomplete │
           │ 5. emit run.cancelled      │
           └────────────────────────────┘
```

---

## 8. Streaming Protocols: SSE vs WebSocket

### 8.1 Comparison

| Aspect | Server-Sent Events (SSE) | WebSocket |
|--------|-------------------------|-----------|
| **Direction** | Server → Client only | Bidirectional |
| **Protocol** | HTTP/1.1 with text format | `ws://` with binary frames |
| **Reconnection** | Automatic with `Last-Event-ID` | Manual |
| **Heartbeats** | Required (keep-alive comments) | Not required (ping/pong frames) |
| **Proxy compatibility** | Good (standard HTTP) | May need special config |
| **Browser support** | Universal | Universal |
| **Implementation** | Simpler (just HTTP) | More complex (upgrade handshake) |
| **Overhead** | Higher (text headers per event) | Lower (binary frames) |

### 8.2 When to Use Each

**SSE is preferred when:**
- You only need server-to-client streaming
- You want simpler infrastructure (works through most proxies)
- Browser auto-reconnection is valuable
- You're already serving HTML over HTTP

**WebSocket is preferred when:**
- You need bidirectional communication (e.g., sending commands to server)
- Latency is critical
- You have high message frequency
- You need full-duplex communication

### 8.3 Reconnection and Resume

Both transports support resumption via `after_seq`:

```typescript
// Frontend reconnects and requests events since last known seq
const afterSeq = store.getState().chat.conversations[conversationId].lastSeq;
const options = {
  baseUrl,
  conversationId,
  afterSeq,  // Resume from here
  signal: abortController.signal,
  onEvent: (event) => dispatch(receiveEvent({ conversationId, event })),
};
await streamFn(options);
```

---

## 9. State Management and Hydration

### 9.1 Hydration Process

When a client (re)connects to a conversation:

1. **Fetch snapshot** via `GET /v1/chat/conversations/:id`
   ```typescript
   const { conversation } = await getConversation(baseUrl, conversationId);
   dispatch(hydrateConversation(conversation));
   ```

2. **Subscribe to stream** via `GET /v1/chat/conversations/:id/events?after_seq=<lastSeq>`
   ```typescript
   const sub = await store.Subscribe(conversationId, lastSeq);
   // sub.Replay contains all events since lastSeq
   // sub.C receives live events
   ```

3. **Replay missed events** (sub.Replay)
   ```go
   // Backend sends all events with seq > afterSeq
   for _, evt := range sub.Replay {
       send(evt)
   }
   ```

4. **Continue with live stream** (sub.C)
   ```typescript
   for await (const event of stream) {
       dispatch(receiveEvent(event));
   }
   ```

### 9.2 Why Hydration Matters

Without hydration, a client would need to replay the entire event history every time it connects. For a long conversation with hundreds of messages, this would be:

- **Slow**: Re-fetching and re-applying hundreds of events
- **Wasteful**: Server would rebuild the snapshot for every client
- **Inconsistent**: Race conditions during replay

Hydration solves this by:
- Fetching the pre-computed snapshot (O(1) for any conversation size)
- Only streaming events since the snapshot was taken (typically 0-10 events)

---

## 10. Concurrency and Cancellation

### 10.1 Worker Pool

The service uses a bounded worker pool:

```go
type Config struct {
    WorkerCount int  // Number of concurrent workers (default: 1 in this impl)
}

for i := 0; i < cfg.WorkerCount; i++ {
    go svc.worker()
}
```

Each worker processes one run at a time, reading from a buffered channel:

```go
type Service struct {
    queue chan workItem  // Buffered 128, non-blocking send
}
```

### 10.2 Queue Cancellation

When a queued run is cancelled, the worker simply skips it:

```go
func (s *Service) process(item workItem) {
    s.mu.Lock()
    control, ok := s.controls[item.RunID]
    if !ok {
        s.mu.Unlock()
        return
    }
    if control.status == "cancelled" {  // Already cancelled
        s.mu.Unlock()
        return
    }
    // ... start processing
}
```

### 10.3 Context Cancellation

The LLM streaming uses Go's `context.Context` for cancellation:

```go
func (s *Service) process(item workItem) {
    ctx, cancel := context.WithCancel(context.Background())
    control.cancelFunc = cancel
    control.status = "running"
    s.mu.Unlock()
    
    // LLM will check ctx.Done() during streaming
    err := s.llm.Stream(ctx, StreamRequest{...})
    
    select {
    case <-ctx.Done():
        // Context was cancelled
    default:
        // Normal completion
    }
}
```

The mock LLM checks for cancellation between tokens:

```go
for i, word := range words {
    select {
    case <-ctx.Done():
        return ctx.Err()  // Stop immediately
    default:
    }
    // Emit text delta
    time.Sleep(m.TokenDelay)
}
```

---

## 11. Cross-Tab Synchronization

### 11.1 BroadcastChannel API

The frontend uses the `BroadcastChannel` API for cross-tab communication:

```typescript
useEffect(() => {
    if (typeof BroadcastChannel === 'undefined') return;
    
    const channel = new BroadcastChannel(`llm-chat-reference:${conversationId}`);
    
    channel.onmessage = (message) => {
        const payload = message.data;
        if (payload.sourceTabId === tabIdRef.current) return;
        
        if (payload.kind === 'optimistic-message') {
            // Add other tab's optimistic message
            dispatch(addOptimisticMessage(payload));
        }
        if (payload.kind === 'server-event') {
            // Apply other tab's server event
            dispatch(receiveEvent(payload));
        }
    };
    
    return () => channel.close();
}, [conversationId]);
```

### 11.2 Message Types

```typescript
type BroadcastPayload =
    | { 
        kind: 'optimistic-message';
        sourceTabId: string;
        conversationId: string;
        message: MessageState;
      }
    | { 
        kind: 'server-event';
        sourceTabId: string;
        conversationId: string;
        event: EventEnvelope;
      };
```

### 11.3 Synchronization Guarantees

- **Optimistic messages** appear in all tabs immediately (before server confirmation)
- **Server events** are applied to all tabs when received by any tab
- **No conflicts**: The server is authoritative; events have monotonic sequence numbers
- **Graceful degradation**: If `BroadcastChannel` is unavailable, tabs work independently

---

## 12. API Reference

### 12.1 Create Conversation

```
POST /v1/chat/conversations
```

Creates a new conversation.

**Request Body:** Empty

**Response (201 Created):**
```json
{
  "conversationId": "conv_1"
}
```

**File Reference:** `http.go` → `handleCreateConversation`

---

### 12.2 Get Conversation Snapshot

```
GET /v1/chat/conversations/:conversationId
```

Fetches the current conversation state and cursor.

**Response (200 OK):**
```json
{
  "conversation": {
    "id": "conv_1",
    "lastSeq": 42,
    "messageOrder": ["msg_1", "msg_2", "msg_3"],
    "messagesById": { ... },
    "runsById": { ... },
    "blocksById": { ... }
  },
  "cursor": {
    "lastSeq": 42
  }
}
```

**File Reference:** `http.go` → `handleGetConversation`

---

### 12.3 Stream Events (SSE)

```
GET /v1/chat/conversations/:conversationId/events
```

Opens a Server-Sent Events stream for real-time event delivery.

**Query Parameters:**
| Parameter | Type | Description |
|-----------|------|-------------|
| `after_seq` | integer | Only return events with seq > this value |
| `close_after` | integer | Close stream after N events (for testing) |

**Headers:**
- `Accept: text/event-stream`
- `Last-Event-ID: <seq>` (alternative to `after_seq` query param)

**Response Format:**
```
id: 43
event: chat.event
data: {"id":"43","seq":43,"type":"text.delta","data":{"text":"Hello"}}

id: 44
event: chat.event
data: {"id":"44","seq":44,"type":"text.delta","data":{"text":" World"}}
```

**Heartbeats:** Every 20 seconds, a `: ping\n\n` comment is sent.

**File Reference:** `sse.go`

---

### 12.4 Stream Events (WebSocket)

```
GET /v1/chat/conversations/:conversationId/ws
```

Opens a WebSocket connection for real-time event delivery.

**Query Parameters:**
| Parameter | Type | Description |
|-----------|------|-------------|
| `after_seq` | integer | Only return events with seq > this value |
| `close_after` | integer | Close stream after N events (for testing) |

**WebSocket URL:** `ws://host/v1/chat/conversations/:id/ws?after_seq=0`

**Message Format:** Raw JSON of the event object.

**File Reference:** `websocket.go`

---

### 12.5 Send Message

```
POST /v1/chat/conversations/:conversationId/messages
```

Submits a new message and starts a run.

**Request Body:**
```json
{
  "message": {
    "clientMessageId": "client-abc-123",
    "parts": [
      { "type": "text", "text": "Hello, world!" }
    ]
  }
}
```

**Response (202 Accepted):**
```json
{
  "conversationId": "conv_1",
  "runId": "run_5",
  "messageId": "msg_42"
}
```

**File Reference:** `http.go` → `handlePostMessage`

---

### 12.6 Cancel Run

```
POST /v1/chat/runs/:runId/cancel
```

Requests cancellation of a running or queued run.

**Response (200 OK):**
```json
{
  "ok": true,
  "run": {
    "id": "run_5",
    "conversationId": "conv_1",
    "status": "cancelling",
    ...
  }
}
```

**File Reference:** `http.go` → `handleCancelRun`

---

### 12.7 Health Check

```
GET /healthz
```

Returns server health status.

**Response (200 OK):**
```json
{
  "ok": true
}
```

---

## 13. Key File Reference

### Backend Files

| File | Lines | Purpose |
|------|-------|---------|
| `backend/cmd/server/main.go` | 29 | Entry point, wiring, CLI flags |
| `backend/internal/chat/types.go` | 88 | Domain types: Message, Run, Block, Event, etc. |
| `backend/internal/chat/store.go` | 117 | Event store, snapshot management, subscriptions |
| `backend/internal/chat/service.go` | 163 | Business logic, worker pool, message/cancel handlers |
| `backend/internal/chat/reducer.go` | 171 | Pure event→snapshot transformation functions |
| `backend/internal/chat/http.go` | 118 | HTTP handlers, routing, middleware |
| `backend/internal/chat/sse.go` | 78 | SSE streaming protocol implementation |
| `backend/internal/chat/websocket.go` | 93 | WebSocket protocol implementation |
| `backend/internal/chat/mockllm.go` | 80 | Mock LLM for testing and demos |
| `backend/internal/chat/service_test.go` | 90 | Tests for hydration and cancellation |

### Frontend Files

| File | Lines | Purpose |
|------|-------|---------|
| `frontend/src/app/store.ts` | 19 | Redux store configuration |
| `frontend/src/chat/types.ts` | 59 | TypeScript domain types |
| `frontend/src/chat/api.ts` | 52 | REST API client functions |
| `frontend/src/chat/chatSlice.ts` | 197 | Redux reducer and actions |
| `frontend/src/chat/useConversation.ts` | 120 | React hook tying it all together |
| `frontend/src/chat/sse.ts` | 53 | SSE transport client |
| `frontend/src/chat/websocket.ts` | 39 | WebSocket transport client |

---

## 14. Implementation Phases and Future Work

### 14.1 Current State (Phase 0 - Reference)

The current implementation is explicitly a reference implementation:

- ✅ Complete event-driven architecture
- ✅ Dual streaming transports (SSE and WebSocket)
- ✅ Resumable streams with cursor pagination
- ✅ Optimistic UI updates
- ✅ Cross-tab synchronization via BroadcastChannel
- ✅ Cancellation at all stages (queued, running)
- ❌ **No persistence**: In-memory storage only
- ❌ **No authentication**: No auth headers or tokens
- ❌ **No rate limiting**: Unlimited message submission
- ❌ **Single node**: No distributed deployment support

### 14.2 Phase 1: Persistence

Add durable storage to replace in-memory store:

**Files to modify:**
- `store.go`: Add interface for storage backends
- Create `persistence/postgres.go` (or similar)
- Update `main.go` to initialize persistence

**Key changes:**

```go
// New interface for storage
type ConversationStore interface {
    SaveEvent(evt Event) error
    GetSnapshot(id string) (*ConversationSnapshot, error)
    GetEventsSince(id string, afterSeq int64) ([]Event, error)
}
```

**Considerations:**
- Event log should be append-only (never update/delete events)
- Consider partitioning by conversation for scaling
- Snapshot can be rebuilt from events if needed

### 14.3 Phase 2: Authentication

Add user authentication and conversation ownership:

**Changes needed:**
- Auth middleware in `http.go`
- User ID on conversations and runs
- Access control checks on API handlers
- Client SDK update to include auth tokens

### 14.4 Phase 3: Real LLM Integration

Replace `MockLLM` with real LLM backend:

**Interface to implement:**

```go
type LLM interface {
    Stream(ctx context.Context, req StreamRequest) error
}
```

**Considerations:**
- Rate limiting per user
- Token counting and quota
- Model selection per conversation
- Function calling / tool use

### 14.5 Phase 4: Scaling

Handle multiple concurrent users:

**Changes:**
- Worker pool size > 1
- Redis or similar for pub/sub (broadcasting events to multiple servers)
- Horizontal scaling of API servers
- Load balancing (sticky sessions or event fan-out)

---

## 15. Testing Strategy

### 15.1 Backend Tests

**Current tests** (`service_test.go`):

```go
func TestHydrationSnapshotIncludesAssistantBlocks(t *testing.T)
    // Verifies snapshot includes text, UI, and parsed blocks after completion

func TestQueueCancellationWhileQueued(t *testing.T)
    // Verifies queued runs can be cancelled before processing
```

**Recommended additions:**

```go
func TestRunCancellationWhileRunning(t *testing.T)
    // Verify cancellation works mid-stream

func TestMultipleRunsSequential(t *testing.T)
    // Verify runs process in order when worker pool = 1

func TestSnapshotHydrationReplay(t *testing.T)
    // Verify replay of events from snapshot

func TestConcurrentSubscriptions(t *testing.T)
    // Verify multiple subscribers get all events
```

### 15.2 Frontend Tests

Consider adding tests for:

- Redux reducer logic (event handling)
- Optimistic update reconciliation
- Transport reconnection logic
- Cross-tab sync (harder to test)

### 15.3 Integration Tests

End-to-end tests covering:

1. Full message flow (submit → stream → complete)
2. Cancellation at each stage
3. Reconnection scenarios
4. Multi-tab synchronization

---

## 16. Risks, Tradeoffs, and Open Questions

### 16.1 Current Limitations

| Limitation | Impact | Mitigation |
|-----------|--------|------------|
| In-memory storage | Data lost on restart | Phase 1: Add persistence |
| Single worker | Only one LLM run at a time | Phase 4: Increase worker count |
| No auth | Anyone can read/write | Phase 2: Add authentication |
| No persistence | No conversation history | Phase 1: Add storage |

### 16.2 Architectural Tradeoffs

**Event Log vs. Direct Mutation:**

*Pros:*
- Complete audit trail
- Easy to replay and debug
- Natural fit for streaming (emit → store → fan-out)

*Cons:*
- Storage grows indefinitely
- Snapshot rebuild on every read
- More complex than simple CRUD

**Decision:** Event log is appropriate for this use case because:
1. Chat history is inherently chronological
2. Real-time updates benefit from event emission
3. Audit trail is valuable for debugging LLM interactions

### 16.3 Open Questions

1. **Event retention**: How long should events be kept? Delete old conversations after 30 days?

2. **Snapshot caching**: Should snapshots be cached, or always rebuilt from events?

3. **Event schema versioning**: When adding new event types, how to handle old events?

4. **Client protocol**: Will other clients (mobile, CLI) use this API? Should it be versioned?

5. **LLM abstraction**: Is the current `LLM` interface flexible enough for real LLM backends?

---

## References

### Source Files

- Main entry: `backend/cmd/server/main.go`
- Domain types: `backend/internal/chat/types.go`
- Event store: `backend/internal/chat/store.go`
- Business logic: `backend/internal/chat/service.go`
- State reducer: `backend/internal/chat/reducer.go`
- HTTP handlers: `backend/internal/chat/http.go`
- SSE streaming: `backend/internal/chat/sse.go`
- WebSocket streaming: `backend/internal/chat/websocket.go`
- Mock LLM: `backend/internal/chat/mockllm.go`
- Backend tests: `backend/internal/chat/service_test.go`

### Frontend Files

- Redux store: `frontend/src/app/store.ts`
- Types: `frontend/src/chat/types.ts`
- API client: `frontend/src/chat/api.ts`
- State slice: `frontend/src/chat/chatSlice.ts`
- Conversation hook: `frontend/src/chat/useConversation.ts`
- SSE client: `frontend/src/chat/sse.ts`
- WebSocket client: `frontend/src/chat/websocket.ts`

### External Resources

- [Server-Sent Events (W3C)](https://html.spec.whatwg.org/multipage/server-sent-events.html)
- [WebSocket Protocol (RFC 6455)](https://datatracker.ietf.org/doc/html/rfc6455)
- [BroadcastChannel API (MDN)](https://developer.mozilla.org/en-US/docs/Web/API/BroadcastChannel_API)
- [Redux Toolkit](https://redux-toolkit.js.org/)
- [Event Sourcing pattern (Martin Fowler)](https://martinfowler.com/eaaDev/EventSourcing.html)
