package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"
)

func main() {
	wallet := NewWallet()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"service": "wallet-api",
			"status":  "running",
			"endpoints": map[string]string{
				"create_account": "POST /accounts",
				"deposit":        "POST /accounts/{id}/deposit",
				"balance":        "GET /accounts/{id}/balance",
				"transfer":       "POST /transfers",
				"health":         "GET /healthz",
			},
		})
	})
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
