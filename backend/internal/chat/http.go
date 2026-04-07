package chat

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

type Server struct {
	service   *Service
	staticDir string
	mux       *http.ServeMux
}

func NewServer(service *Service, staticDir string) http.Handler {
	srv := &Server{service: service, staticDir: staticDir, mux: http.NewServeMux()}
	srv.routes()
	return corsMiddleware(loggingMiddleware(srv.mux))
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.handleHealthz)
	s.mux.HandleFunc("POST /v1/chat/conversations", s.handleCreateConversation)
	s.mux.HandleFunc("GET /v1/chat/conversations/{conversationId}", s.handleGetConversation)
	s.mux.HandleFunc("GET /v1/chat/conversations/{conversationId}/events", s.handleConversationEventsSSE)
	s.mux.HandleFunc("GET /v1/chat/conversations/{conversationId}/ws", s.handleConversationEventsWS)
	s.mux.HandleFunc("POST /v1/chat/conversations/{conversationId}/messages", s.handlePostMessage)
	s.mux.HandleFunc("POST /v1/chat/runs/{runId}/cancel", s.handleCancelRun)

	if s.staticDir != "" {
		if info, err := os.Stat(s.staticDir); err == nil && info.IsDir() {
			fs := http.FileServer(http.Dir(s.staticDir))
			s.mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				path := filepath.Join(s.staticDir, filepath.Clean(r.URL.Path))
				if _, err := os.Stat(path); err == nil {
					fs.ServeHTTP(w, r)
					return
				}
				http.ServeFile(w, r, filepath.Join(s.staticDir, "index.html"))
			}))
		}
	}
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleCreateConversation(w http.ResponseWriter, r *http.Request) {
	conv := s.service.CreateConversation()
	writeJSON(w, http.StatusCreated, map[string]any{"conversationId": conv.ID})
}

func (s *Server) handleGetConversation(w http.ResponseWriter, r *http.Request) {
	conversationID := r.PathValue("conversationId")
	snapshot, err := s.service.Store().ConversationSnapshot(conversationID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"conversation": snapshot, "cursor": map[string]any{"lastSeq": snapshot.LastSeq}})
}

type postMessageBody struct {
	Message struct {
		ClientMessageID string `json:"clientMessageId"`
		Parts           []Part `json:"parts"`
	} `json:"message"`
}

func (s *Server) handlePostMessage(w http.ResponseWriter, r *http.Request) {
	conversationID := r.PathValue("conversationId")
	var body postMessageBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if len(body.Message.Parts) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "message.parts is required"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	result, err := s.service.SubmitMessage(ctx, conversationID, SubmitMessageRequest{ClientMessageID: body.Message.ClientMessageID, Parts: body.Message.Parts})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, result)
}

func (s *Server) handleCancelRun(w http.ResponseWriter, r *http.Request) {
	runID := r.PathValue("runId")
	run, err := s.service.CancelRun(runID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "run": run})
}

func (s *Server) handleConversationEventsSSE(w http.ResponseWriter, r *http.Request) {
	conversationID := r.PathValue("conversationId")
	sub, err := s.service.Store().Subscribe(conversationID, parseAfterSeq(r))
	if err != nil {
		writeError(w, err)
		return
	}
	err = streamSSE(w, r, sub, parseCloseAfter(r))
	if err != nil && !errors.Is(err, errIntentionalClose) && !errors.Is(err, context.Canceled) {
		log.Printf("sse stream ended with error: %v", err)
	}
}

func (s *Server) handleConversationEventsWS(w http.ResponseWriter, r *http.Request) {
	conversationID := r.PathValue("conversationId")
	sub, err := s.service.Store().Subscribe(conversationID, parseAfterSeq(r))
	if err != nil {
		writeError(w, err)
		return
	}
	err = streamWebSocket(w, r, sub, parseCloseAfter(r))
	if err != nil && !errors.Is(err, errIntentionalClose) && !errors.Is(err, context.Canceled) {
		log.Printf("websocket stream ended with error: %v", err)
	}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrConversationNotFound):
		writeJSON(w, http.StatusNotFound, map[string]any{"error": err.Error()})
	default:
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
	}
}

func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start).Round(time.Millisecond))
	})
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Last-Event-ID")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
