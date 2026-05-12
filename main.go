package main

import (
	"log"
	"net/http"
)

func main() {
	cfg, err := LoadConfig()
	if err != nil {
		log.Fatal(err)
	}
	jf := NewJellyfinClient(cfg)
	adapter := NewAdapter(cfg, jf)
	server := NewServer(cfg, adapter)
	log.Printf("listening on %s", cfg.Listen)
	log.Fatal(http.ListenAndServe(cfg.Listen, server))
}
