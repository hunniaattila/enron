package main

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestRunFinishesActiveRequest(t *testing.T) {
	timeout, stop := context.WithTimeout(t.Context(), 5*time.Second)
	defer stop()
	ctx, cancel := context.WithCancel(timeout)
	defer cancel()

	addr := make(chan string, 1)
	shuttingDown := make(chan struct{})
	server := &http.Server{
		Addr: "127.0.0.1:0",
		BaseContext: func(l net.Listener) context.Context {
			addr <- l.Addr().String()
			return timeout
		},
		Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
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
	go func() { done <- run(ctx, server, slog.New(slog.DiscardHandler)) }()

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
	case <-timeout.Done():
		t.Fatal("server did not stop")
	}
}
