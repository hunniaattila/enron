package api

import (
	"encoding/json"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hunniaattila/enron/internal/ingestion"
)

type stubService struct {
	status ingestion.Status
}

func (s stubService) Status() ingestion.Status {
	return s.status
}

func TestHealthz(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()

	NewHandler(stubService{}, slog.New(slog.DiscardHandler)).ServeHTTP(rec, req)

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
			NewHandler(service, slog.New(slog.DiscardHandler)).ServeHTTP(rec, req)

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
