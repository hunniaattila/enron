package ingestion

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestWorkerPublishesRankings(t *testing.T) {
	data := testArchive(t,
		"From: a@example.test\n\nFirst",
		"invalid header\n\n",
		"From: b@example.test\n\nSecond",
		"From: b@example.test\n\nThird",
	)
	s := runArchive(t, data)
	if got := s.Status().Progress; got != (Progress{Processed: 4, Malformed: 1}) {
		t.Fatalf("unexpected progress: %+v", got)
	}
	want := []SenderCount{
		{Sender: "b@example.test", Count: 2},
		{Sender: "a@example.test", Count: 1},
	}
	if got, state := s.TopSenders(); state != StateCompleted || !slices.Equal(got, want) {
		t.Errorf("unexpected result: %v, %v", state, got)
	}
}

func TestWorkerRejectsTruncatedArchive(t *testing.T) {
	data := testArchive(t, "From: a@example.test\n\nFirst")
	s := runArchive(t, data[:len(data)-1])
	if got, state := s.TopSenders(); state != StateFailed || got != nil {
		t.Errorf("unexpected result: %v, %v", state, got)
	}
}

func runArchive(t *testing.T, data []byte) *Service {
	t.Helper()
	body := &trackedBody{Reader: strings.NewReader(string(data))}
	s := newTestService(&http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: body}, nil
	})})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := s.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.Wait(ctx); err != nil {
		t.Fatal(err)
	}
	if !body.closed {
		t.Error("worker left the HTTP response open")
	}
	return s
}

func TestWorkerRejectsCancelledStart(t *testing.T) {
	s := newTestService(http.DefaultClient)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := s.Start(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", err)
	}
	if got := s.Status().State; got != StateIdle {
		t.Errorf("got %v, want idle", got)
	}
}

func TestWorkerCancellation(t *testing.T) {
	started := make(chan struct{})
	s := newTestService(&http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		close(started)
		<-req.Context().Done()
		return nil, req.Context().Err()
	})})
	timeout, stop := context.WithTimeout(t.Context(), 5*time.Second)
	defer stop()
	ctx, cancel := context.WithCancel(timeout)
	defer cancel()

	if err := s.Start(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-timeout.Done():
		t.Fatal("download did not start")
	}
	if err := s.Start(ctx); !errors.Is(err, ErrAlreadyRunning) {
		t.Fatalf("second start returned %v", err)
	}
	cancel()
	if err := s.Wait(timeout); err != nil {
		t.Fatal(err)
	}
	if got := s.Status().State; got != StateFailed {
		t.Errorf("got %v after cancellation, want failed", got)
	}
}
