package chat

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

var errIntentionalClose = errors.New("intentional stream close")

func writeSSEEvent(w http.ResponseWriter, evt Event) error {
	payload, err := json.Marshal(evt)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "id: %s\n", evt.ID); err != nil {
		return err
	}
	if _, err := fmt.Fprint(w, "event: chat.event\n"); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "data: %s\n\n", payload); err != nil {
		return err
	}
	if flusher, ok := w.(http.Flusher); ok {
		flusher.Flush()
	}
	return nil
}

func streamSSE(w http.ResponseWriter, r *http.Request, sub *Subscription, closeAfter int) error {
	defer sub.Cancel()
	headers := w.Header()
	headers.Set("Content-Type", "text/event-stream")
	headers.Set("Cache-Control", "no-cache")
	headers.Set("Connection", "keep-alive")
	headers.Set("X-Accel-Buffering", "no")
	if _, ok := w.(http.Flusher); !ok {
		return fmt.Errorf("response writer does not implement http.Flusher")
	}
	if _, err := fmt.Fprint(w, ": ok\n\n"); err != nil {
		return err
	}
	if flusher, ok := w.(http.Flusher); ok {
		flusher.Flush()
	}
	sent := 0
	send := func(evt Event) error {
		if err := writeSSEEvent(w, evt); err != nil {
			return err
		}
		sent++
		if closeAfter > 0 && sent >= closeAfter {
			return errIntentionalClose
		}
		return nil
	}
	for _, evt := range sub.Replay {
		if err := send(evt); err != nil {
			return err
		}
	}
	heartbeat := time.NewTicker(20 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return r.Context().Err()
		case <-heartbeat.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return err
			}
			if flusher, ok := w.(http.Flusher); ok {
				flusher.Flush()
			}
		case evt, ok := <-sub.C:
			if !ok {
				return nil
			}
			if err := send(evt); err != nil {
				return err
			}
		}
	}
}

func parseAfterSeq(r *http.Request) int64 {
	if raw := r.URL.Query().Get("after_seq"); raw != "" {
		if seq, err := strconv.ParseInt(raw, 10, 64); err == nil {
			return seq
		}
	}
	if raw := r.Header.Get("Last-Event-ID"); raw != "" {
		if seq, err := strconv.ParseInt(raw, 10, 64); err == nil {
			return seq
		}
	}
	return 0
}

func parseCloseAfter(r *http.Request) int {
	if raw := r.URL.Query().Get("close_after"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			return n
		}
	}
	return 0
}
