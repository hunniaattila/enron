package main

import (
	"log"
	"net/http"
	"time"

	"github.com/hunniaattila/enron/internal/api"
)

func main() {
	server := &http.Server{
		Addr:              ":8080",
		Handler:           api.NewHandler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("Starting HTTP server on %s", server.Addr)
	log.Fatal(server.ListenAndServe())
}
