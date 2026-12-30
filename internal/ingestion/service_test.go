package ingestion

import (
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"testing"
)

func newTestService(client *http.Client) *Service {
	return NewService(client, datasetURL, slog.New(slog.DiscardHandler))
}

func TestServiceRetryAfterFailure(t *testing.T) {
	s := newTestService(http.DefaultClient)
	if got := s.Status(); got.State != StateIdle || got.State.Finished() {
		t.Fatalf("unexpected initial status: %+v", got)
	}
	if !s.begin() {
		t.Fatal("first start rejected")
	}
	p := Progress{Processed: 42, Malformed: 1}
	s.reportProgress(p)
	if s.begin() {
		t.Fatal("accepted a second start while running")
	}
	if got := s.Status(); got.State != StateRunning || got.State.Finished() || got.Progress != p {
		t.Fatalf("unexpected running status: %+v", got)
	}

	s.finish(nil, errors.New("download interrupted"))
	if got := s.Status(); got.State != StateFailed || !got.State.Finished() || got.Progress != p {
		t.Fatalf("unexpected failed status: %+v", got)
	}
	if !s.begin() || s.Status() != (Status{State: StateRunning}) {
		t.Fatal("retry should start with zero progress")
	}
}

func TestServiceRestartAfterSuccess(t *testing.T) {
	s := newTestService(http.DefaultClient)
	s.begin()
	s.reportProgress(Progress{Processed: 2})
	want := []SenderCount{{Sender: "a@example.test", Count: 2}}
	s.finish(want, nil)

	got, state := s.TopSenders()
	if state != StateCompleted || !state.Finished() || !slices.Equal(got, want) {
		t.Fatalf("unexpected result: %v, %v", state, got)
	}
	got[0].Count = 99
	if again, _ := s.TopSenders(); again[0].Count != 2 {
		t.Fatal("caller modified the stored rankings")
	}

	if !s.begin() || s.Status() != (Status{State: StateRunning}) {
		t.Fatal("restart should start with zero progress")
	}
	if results, state := s.TopSenders(); state != StateRunning || results != nil {
		t.Fatal("previous rankings still available after restart")
	}
}

func TestServiceConcurrentStarts(t *testing.T) {
	s := newTestService(http.DefaultClient)
	start := make(chan struct{})
	accepted := make(chan bool, 2)
	for range 2 {
		go func() {
			<-start
			accepted <- s.begin()
		}()
	}
	close(start)
	first, second := <-accepted, <-accepted
	if first == second {
		t.Fatal("expected exactly one accepted start")
	}
}
