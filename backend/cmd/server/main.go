package main

import (
	"flag"
	"log"
	"net/http"
	"path/filepath"
	"time"

	"llm-chat-reference/backend/internal/chat"
)

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	staticDir := flag.String("static-dir", filepath.Clean("../../frontend/dist"), "optional static asset directory")
	tokenDelay := flag.Duration("token-delay", 120*time.Millisecond, "mock token delay")
	flag.Parse()

	store := chat.NewStore()
	llm := chat.NewMockLLM(*tokenDelay)
	service := chat.NewService(store, llm, chat.Config{WorkerCount: 1})
	handler := chat.NewServer(service, *staticDir)

	log.Printf("listening on %s", *addr)
	if err := http.ListenAndServe(*addr, handler); err != nil {
		log.Fatal(err)
	}
}
