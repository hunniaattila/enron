package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"

	"github.com/hunniaattila/enron/internal/ingestion"
)

type stalledTransport struct{}

func (stalledTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	<-req.Context().Done()
	return nil, req.Context().Err()
}

func TestStalledDownloadAllowsRetry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client := newDatasetClient()
		client.Transport = stalledTransport{}
		service := ingestion.NewService(client, datasetURL, slog.New(slog.DiscardHandler))

		// Each attempt gets its own deadline while the application stays alive.
		for attempt := 1; attempt <= 2; attempt++ {
			start := time.Now()
			if err := service.Start(t.Context()); err != nil {
				t.Fatalf("attempt %d: start: %v", attempt, err)
			}
			if err := service.Wait(t.Context()); err != nil {
				t.Fatalf("attempt %d: wait: %v", attempt, err)
			}
			if elapsed := time.Since(start); elapsed != 30*time.Minute {
				t.Fatalf("attempt %d: elapsed %v, want 30m", attempt, elapsed)
			}
			if got := service.Status().State; got != ingestion.StateFailed {
				t.Fatalf("attempt %d: got %v, want failed", attempt, got)
			}
		}
	})
}

func TestServerClosesIncompleteRequest(t *testing.T) {
	server := httptest.NewUnstartedServer(nil)
	server.Config = newServer(slog.New(slog.DiscardHandler), http.NotFoundHandler())
	// Shorten the wait while preserving a disabled read timeout.
	server.Config.ReadTimeout = min(server.Config.ReadTimeout, 100*time.Millisecond)
	server.Start()
	defer server.Close()

	conn, err := net.DialTimeout("tcp", server.Listener.Addr().String(), 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}

	// Declare a body but leave it unfinished. The server must close the connection.
	if _, err := io.WriteString(conn, "GET /healthz HTTP/1.1\r\nHost: localhost\r\nContent-Length: 1\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(io.Discard, conn); err != nil {
		t.Fatalf("waiting for server to close the connection: %v", err)
	}
}

func TestShutdownPreservesListenError(t *testing.T) {
	bindErr := errors.New("address already in use")
	serveErr := make(chan error, 1)
	serveErr <- bindErr

	if err := shutdown(t.Context(), &http.Server{}, serveErr); !errors.Is(err, bindErr) {
		t.Fatalf("shutdown returned %v, want the original bind error", err)
	}
}

func TestRunFinishesActiveRequest(t *testing.T) {
	timeout, stop := context.WithTimeout(t.Context(), 5*time.Second)
	defer stop()
	ctx, cancel := context.WithCancel(timeout)
	defer cancel()

	addr := make(chan string, 1)
	shuttingDown := make(chan struct{})
	handlerDone := make(chan struct{})
	server := &http.Server{
		Addr: "127.0.0.1:0",
		BaseContext: func(l net.Listener) context.Context {
			addr <- l.Addr().String()
			return timeout
		},
		Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			defer close(handlerDone)
			cancel()
			select {
			case <-shuttingDown:
				w.WriteHeader(http.StatusNoContent)
			case <-timeout.Done():
				t.Error("shutdown did not start")
			}
		}),
	}
	server.RegisterOnShutdown(func() { close(shuttingDown) })
	defer server.Close()

	done := make(chan error, 1)
	waitCalled := false
	wait := func(shutdownCtx context.Context) error {
		waitCalled = true
		select {
		case <-handlerDone:
		default:
			t.Error("worker wait started before the handler returned")
		}
		if _, ok := shutdownCtx.Deadline(); !ok {
			t.Error("worker wait has no deadline")
		}
		return shutdownCtx.Err()
	}
	go func() { done <- run(ctx, server, slog.New(slog.DiscardHandler), wait) }()

	select {
	case address := <-addr:
		client := &http.Client{Timeout: 5 * time.Second}
		resp, err := client.Get("http://" + address)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusNoContent {
			t.Errorf("got status %d, want 204", resp.StatusCode)
		}
	case err := <-done:
		t.Fatalf("server exited before listening: %v", err)
	case <-timeout.Done():
		t.Fatal("server did not start")
	}

	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
		if !waitCalled {
			t.Error("server exited without waiting for ingestion")
		}
	case <-timeout.Done():
		t.Fatal("server did not stop")
	}
}
