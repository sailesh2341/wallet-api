package main

import (
	"log"
	"net/http"
	"os"
	"time"
)

func main() {
	wallet := NewWallet()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.Handle("/", NewHandler(wallet))

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	server := &http.Server{
		Addr:              ":" + port,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("wallet API listening on %s (in-memory storage)", server.Addr)
	log.Fatal(server.ListenAndServe())
}
