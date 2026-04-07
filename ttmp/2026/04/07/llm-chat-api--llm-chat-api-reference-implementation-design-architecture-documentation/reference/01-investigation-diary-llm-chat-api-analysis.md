---
title: Investigation Diary - LLM Chat API Analysis
doc-type: reference
status: active
intent: investigation-record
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

# Investigation Diary: LLM Chat API Analysis

---

## Session: Initial Analysis (2026-04-07)

### What worked

- Successfully read and analyzed all Go backend source files
- Successfully read and analyzed all TypeScript frontend source files
- Created docmgr ticket with proper directory structure
- Created design doc with comprehensive coverage
- Created investigation diary with file-backed evidence

### What didn't work

- Initial attempt to run `docmgr status` failed because `ttmp` directory didn't exist
- Required creating the `ttmp` directory before running docmgr commands

### Investigation evidence

**Backend file inventory:**
- `backend/cmd/server/main.go` - 29 lines, entry point
- `backend/internal/chat/types.go` - 88 lines, domain types
- `backend/internal/chat/store.go` - 117 lines, event store
- `backend/internal/chat/service.go` - 163 lines, business logic
- `backend/internal/chat/reducer.go` - 171 lines, event handlers
- `backend/internal/chat/http.go` - 118 lines, HTTP handlers
- `backend/internal/chat/sse.go` - 78 lines, SSE streaming
- `backend/internal/chat/websocket.go` - 93 lines, WebSocket
- `backend/internal/chat/mockllm.go` - 80 lines, mock LLM
- `backend/internal/chat/service_test.go` - 90 lines, tests

**Frontend file inventory:**
- `frontend/src/app/store.ts` - 19 lines, Redux store
- `frontend/src/chat/types.ts` - 59 lines, TypeScript types
- `frontend/src/chat/api.ts` - 52 lines, API client
- `frontend/src/chat/chatSlice.ts` - 197 lines, Redux reducer
- `frontend/src/chat/useConversation.ts` - 120 lines, React hook
- `frontend/src/chat/sse.ts` - 53 lines, SSE client
- `frontend/src/chat/websocket.ts` - 39 lines, WebSocket client

### Key findings

1. **Event-driven architecture**: All state changes flow through an append-only event log with monotonic sequence numbers

2. **Dual reducer pattern**: Both backend (`reducer.go`) and frontend (`chatSlice.ts`) implement reducer logic for event→state transformation

3. **Transport independence**: SSE and WebSocket both implement the same subscription interface; stream transport is swappable

4. **Optimistic UI**: Frontend immediately shows user messages with `pending` status, reconciles with server response using `clientMessageId`

5. **Cross-tab sync**: Uses BroadcastChannel API to broadcast optimistic messages and server events between tabs

6. **In-memory store**: No persistence layer; state is lost on restart

### Code review instructions

**For backend reviewers:**
- Verify `store.go:Emit()` correctly assigns sequence numbers
- Check `reducer.go` event handlers match frontend handlers in `chatSlice.ts`
- Ensure cancellation flow in `service.go` handles all states correctly

**For frontend reviewers:**
- Verify `chatSlice.ts` reducer handles all event types from backend
- Check optimistic update reconciliation in `mergeMessage()`
- Ensure `useConversation.ts` reconnection logic handles edge cases

### Next steps

1. Run `docmgr doctor` to validate vocabulary
2. Upload bundle to reMarkable
3. Verify remote listing
4. (Future) Implement persistence layer
5. (Future) Add authentication
6. (Future) Real LLM integration

---

## File Evidence

| File | Lines | Evidence |
|------|-------|----------|
| `/home/manuel/code/wesen/2026-04-07--llm-chat-api/backend/internal/chat/types.go` | 88 | Domain model definitions |
| `/home/manuel/code/wesen/2026-04-07--llm-chat-api/backend/internal/chat/store.go` | 117 | Event store and subscription |
| `/home/manuel/code/wesen/2026-04-07--llm-chat-api/backend/internal/chat/service.go` | 163 | Worker pool and business logic |
| `/home/manuel/code/wesen/2026-04-07--llm-chat-api/backend/internal/chat/reducer.go` | 171 | Backend reducer functions |
| `/home/manuel/code/wesen/2026-04-07--llm-chat-api/backend/internal/chat/http.go` | 118 | HTTP handlers and routing |
| `/home/manuel/code/wesen/2026-04-07--llm-chat-api/backend/internal/chat/sse.go` | 78 | SSE streaming protocol |
| `/home/manuel/code/wesen/2026-04-07--llm-chat-api/backend/internal/chat/websocket.go` | 93 | WebSocket protocol |
| `/home/manuel/code/wesen/2026-04-07--llm-chat-api/backend/internal/chat/mockllm.go` | 80 | Mock LLM implementation |
| `/home/manuel/code/wesen/2026-04-07--llm-chat-api/backend/internal/chat/service_test.go` | 90 | Unit tests |
| `/home/manuel/code/wesen/2026-04-07--llm-chat-api/frontend/src/chat/types.ts` | 59 | TypeScript domain types |
| `/home/manuel/code/wesen/2026-04-07--llm-chat-api/frontend/src/chat/api.ts` | 52 | API client functions |
| `/home/manuel/code/wesen/2026-04-07--llm-chat-api/frontend/src/chat/chatSlice.ts` | 197 | Redux reducer |
| `/home/manuel/code/wesen/2026-04-07--llm-chat-api/frontend/src/chat/useConversation.ts` | 120 | Main React hook |
| `/home/manuel/code/wesen/2026-04-07--llm-chat-api/frontend/src/chat/sse.ts` | 53 | SSE client |
| `/home/manuel/code/wesen/2026-04-07--llm-chat-api/frontend/src/chat/websocket.ts` | 39 | WebSocket client |
