package main

import (
	"log"
	"net/http"
	"time"
)

func main() {
	wallet := NewWallet()
	server := &http.Server{
		Addr:              ":8080",
		Handler:           NewHandler(wallet),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("wallet API listening on %s (in-memory storage)", server.Addr)
	log.Fatal(server.ListenAndServe())
}
