# LLM chat reference implementation

This is a small reference implementation of the event-log chat design discussed earlier.

## What is included

### Backend (`backend/`)
- Go 1.23 API server
- Conversation snapshot + cursor hydration endpoint
- Reducer-derived in-memory conversation state
- Ordered event log with monotonic `seq`
- SSE stream with resume via `after_seq`
- Minimal WebSocket stream with the same cursor contract
- Idempotent run cancellation
- Queue cancellation for queued runs
- Mock LLM source that emits:
  - `message.accepted`
  - `run.queued`
  - `run.started`
  - `text.delta`
  - `ui.mount`
  - `ui.patch`
  - `parsed.delta`
  - `run.completed`
  - `run.failed`
  - `run.cancelled`
- Go tests for hydration and queued cancellation

### Frontend (`frontend/`)
- React + Redux-style state container
- Normalized reducer state
- Optimistic user input using `clientMessageId`
- Backend echo reconciliation
- Hydration from snapshot + live tail replay
- SSE and WebSocket transport switch
- Transport disconnect simulation (`close_after`)
- BroadcastChannel cross-tab optimistic sync
- Progressive UI rendering for embedded UI blocks and parsed blocks

## Backend API

- `POST /v1/chat/conversations`
- `GET /v1/chat/conversations/:conversationId`
- `GET /v1/chat/conversations/:conversationId/events?after_seq=N`
- `GET /v1/chat/conversations/:conversationId/ws?after_seq=N`
- `POST /v1/chat/conversations/:conversationId/messages`
- `POST /v1/chat/runs/:runId/cancel`

## Local run

### Backend

```bash
cd backend
go test ./... -v
go run ./cmd/server -addr :8080
```

### Frontend

The frontend source is in `frontend/`. It expects a normal Vite install:

```bash
cd frontend
npm install
npm run dev
```

Default backend URL in the app is `http://localhost:8080`.

## Demo cases

- Send a normal message to watch text streaming, UI patches, and parsed follow-ups.
- Send two messages quickly, then cancel the second run to test queue cancellation.
- Include `[fail]` in a prompt to force a mock backend run failure.
- Click **Disconnect next stream** to force an SSE or WebSocket disconnect and observe reducer-based resume.
- Open the same conversation in multiple tabs to test BroadcastChannel optimistic sync.

## Notes

- Backend state is authoritative and event-driven.
- Transport state is separate from run state.
- The frontend keeps optimistic user messages until the backend mirrors them back with `message.accepted`.
- Snapshot hydration avoids replaying the full lifetime log on every refresh.
- This reference implementation uses in-memory storage for clarity. Persisting the event log and snapshots is the next obvious extension.
