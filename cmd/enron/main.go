package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/hunniaattila/enron/internal/api"
	"github.com/hunniaattila/enron/internal/ingestion"
)

const datasetURL = "https://www.cs.cmu.edu/~enron/enron_mail_20150507.tar.gz"

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	service := ingestion.NewService(http.DefaultClient, datasetURL, logger)
	server := newServer(logger, api.NewHandler(service, logger))

	if err := run(context.Background(), server, logger); err != nil {
		logger.Error("HTTP server failed", "addr", server.Addr, "error", err)
		os.Exit(1)
	}
}

func newServer(logger *slog.Logger, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              ":8080",
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}
}

func run(parent context.Context, server *http.Server, logger *slog.Logger) error {
	ctx, stop := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
	defer stop()

	serveErr := make(chan error, 1)
	go func() {
		logger.Info("Starting HTTP server", "addr", server.Addr)
		serveErr <- server.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done():
		stop() // Restore default signal handling so a second interrupt can force exit.
	}

	logger.Info("Shutting down HTTP server")
	return shutdown(server, serveErr)
}

func shutdown(server *http.Server, serveErr <-chan error) error {
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	// Cancellation and a failed listen can become ready at the same time.
	if err := <-serveErr; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve HTTP: %w", err)
	}
	return nil
}
