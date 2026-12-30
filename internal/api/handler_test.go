package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/hunniaattila/enron/internal/ingestion"
)

type stubService struct {
	start   func(context.Context) error
	status  ingestion.Status
	senders []ingestion.SenderCount
}

func (s stubService) Start(ctx context.Context) error {
	return s.start(ctx)
}

func (s stubService) Status() ingestion.Status {
	return s.status
}

func (s stubService) TopSenders() ([]ingestion.SenderCount, ingestion.State) {
	return s.senders, s.status.State
}

func TestHealthz(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()

	NewHandler(t.Context(), stubService{}, slog.New(slog.DiscardHandler)).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("GET /healthz returned %d, want 200", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("expected an empty body, got %q", rec.Body.String())
	}
}

func TestStatus(t *testing.T) {
	for _, tc := range []struct {
		state    ingestion.State
		finished bool
		progress ingestion.Progress
	}{
		{ingestion.StateIdle, false, ingestion.Progress{}},
		{ingestion.StateRunning, false, ingestion.Progress{Processed: 12, Malformed: 1}},
		{ingestion.StateCompleted, true, ingestion.Progress{Processed: 42, Malformed: 2}},
		{ingestion.StateFailed, true, ingestion.Progress{Processed: 17, Malformed: 1}},
	} {
		t.Run(string(tc.state), func(t *testing.T) {
			service := stubService{status: ingestion.Status{State: tc.state, Progress: tc.progress}}
			req := httptest.NewRequest(http.MethodGet, "/status", nil)
			rec := httptest.NewRecorder()
			NewHandler(t.Context(), service, slog.New(slog.DiscardHandler)).ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("GET /status returned %d, want 200", rec.Code)
			}
			if got := rec.Header().Get("Content-Type"); got != "application/json" {
				t.Errorf("unexpected Content-Type %q", got)
			}
			if got := rec.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("unexpected Cache-Control %q", got)
			}

			var got map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			want := map[string]any{
				"state":     string(tc.state),
				"finished":  tc.finished,
				"processed": float64(tc.progress.Processed),
				"malformed": float64(tc.progress.Malformed),
			}
			if !maps.Equal(got, want) {
				t.Errorf("got %v, want %v", got, want)
			}
		})
	}
}

func TestTopSenders(t *testing.T) {
	senders := []ingestion.SenderCount{
		{Sender: "z@example.test", Count: 9},
		{Sender: "a@example.test", Count: 3},
	}
	ranked := []any{
		map[string]any{"sender": "z@example.test", "count": float64(9)},
		map[string]any{"sender": "a@example.test", "count": float64(3)},
	}
	unavailable := func(state string) map[string]any {
		return map[string]any{"error": "rankings require a completed ingestion", "state": state}
	}

	for _, tc := range []struct {
		name    string
		state   ingestion.State
		senders []ingestion.SenderCount
		code    int
		want    any
	}{
		{"ranked", ingestion.StateCompleted, senders, http.StatusOK, ranked},
		{"empty", ingestion.StateCompleted, nil, http.StatusOK, []any{}},
		{"idle", ingestion.StateIdle, nil, http.StatusConflict, unavailable("idle")},
		{"running", ingestion.StateRunning, nil, http.StatusConflict, unavailable("running")},
		{"failed", ingestion.StateFailed, nil, http.StatusConflict, unavailable("failed")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := stubService{status: ingestion.Status{State: tc.state}, senders: tc.senders}
			req := httptest.NewRequest(http.MethodGet, "/top-senders", nil)
			rec := httptest.NewRecorder()
			NewHandler(t.Context(), service, slog.New(slog.DiscardHandler)).ServeHTTP(rec, req)

			if rec.Code != tc.code {
				t.Fatalf("got %d, want %d", rec.Code, tc.code)
			}
			if got := rec.Header().Get("Content-Type"); got != "application/json" {
				t.Errorf("unexpected Content-Type %q", got)
			}
			if got := rec.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("unexpected Cache-Control %q", got)
			}

			var got any
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestStart(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		code int
		want map[string]string
	}{
		{"accepted", nil, http.StatusAccepted, nil},
		{"running", ingestion.ErrAlreadyRunning, http.StatusConflict,
			map[string]string{"error": "ingestion already running", "state": "running"}},
		{"shutdown", context.Canceled, http.StatusServiceUnavailable,
			map[string]string{"error": "service shutting down"}},
		{"failure", errors.New("internal details"), http.StatusInternalServerError,
			map[string]string{"error": "could not start ingestion"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			appCtx := t.Context()
			service := stubService{start: func(ctx context.Context) error {
				if ctx != appCtx {
					t.Error("expected the application context")
				}
				return tc.err
			}}
			req := httptest.NewRequest(http.MethodPost, "/start", nil)
			rec := httptest.NewRecorder()
			NewHandler(appCtx, service, slog.New(slog.DiscardHandler)).ServeHTTP(rec, req)

			if rec.Code != tc.code {
				t.Fatalf("got %d, want %d", rec.Code, tc.code)
			}
			if tc.code == http.StatusAccepted {
				if rec.Header().Get("Location") != "/status" || rec.Body.Len() != 0 {
					t.Error("expected an empty response pointing to /status")
				}
				return
			}
			var got map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if !maps.Equal(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}
