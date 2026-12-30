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
	appCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	service := ingestion.NewService(newDatasetClient(), datasetURL, logger)
	server := newServer(logger, api.NewHandler(appCtx, service, logger))
	server.RegisterOnShutdown(stop) // Restore default handling for a second signal.

	err := run(appCtx, server, logger, service.Wait)
	stop()
	if err != nil {
		logger.Error("HTTP server failed", "addr", server.Addr, "error", err)
		os.Exit(1)
	}
}

func newDatasetClient() *http.Client {
	return &http.Client{Timeout: 30 * time.Minute}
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

func run(ctx context.Context, server *http.Server, logger *slog.Logger, wait func(context.Context) error) error {
	serveErr := make(chan error, 1)
	go func() {
		logger.Info("Starting HTTP server", "addr", server.Addr)
		serveErr <- server.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done():
	}

	logger.Info("Shutting down HTTP server and ingestion worker")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Let in-flight start handlers finish before checking for a worker.
	if err := shutdown(shutdownCtx, server, serveErr); err != nil {
		return err
	}
	if err := wait(shutdownCtx); err != nil {
		return fmt.Errorf("wait for ingestion: %w", err)
	}
	return nil
}

func shutdown(ctx context.Context, server *http.Server, serveErr <-chan error) error {
	if err := server.Shutdown(ctx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	// Cancellation and a failed listen can become ready at the same time.
	if err := <-serveErr; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve HTTP: %w", err)
	}
	return nil
}
