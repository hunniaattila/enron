package main

import (
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/hunniaattila/enron/internal/api"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	server := &http.Server{
		Addr:              ":8080",
		Handler:           api.NewHandler(),
		ReadHeaderTimeout: 5 * time.Second,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}

	logger.Info("Starting HTTP server", "addr", server.Addr)
	if err := server.ListenAndServe(); err != nil {
		logger.Error("HTTP server failed", "addr", server.Addr, "error", err)
		os.Exit(1)
	}
}
