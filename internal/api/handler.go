package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/hunniaattila/enron/internal/ingestion"
)

// IngestionService provides the operations used by the HTTP routes.
type IngestionService interface {
	Start(context.Context) error
	Status() ingestion.Status
	TopSenders() ([]ingestion.SenderCount, ingestion.State)
}

type statusResponse struct {
	State     ingestion.State `json:"state"`
	Finished  bool            `json:"finished"`
	Processed int             `json:"processed"`
	Malformed int             `json:"malformed"`
}

type senderResponse struct {
	Sender string `json:"sender"`
	Count  int    `json:"count"`
}

type errorResponse struct {
	Error string          `json:"error"`
	State ingestion.State `json:"state,omitempty"`
}

// NewHandler registers the service's HTTP routes.
// appCtx keeps ingestion alive after the initiating request ends.
func NewHandler(appCtx context.Context, service IngestionService, logger *slog.Logger) http.Handler {
	writeJSON := func(w http.ResponseWriter, code int, body any) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(code)
		if err := json.NewEncoder(w).Encode(body); err != nil {
			logger.Error("Write JSON response", "error", err)
		}
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("POST /start", func(w http.ResponseWriter, _ *http.Request) {
		err := service.Start(appCtx)
		switch {
		case err == nil:
			w.Header().Set("Location", "/status")
			w.WriteHeader(http.StatusAccepted)
		case errors.Is(err, ingestion.ErrAlreadyRunning):
			writeJSON(w, http.StatusConflict, errorResponse{
				Error: "ingestion already running",
				State: ingestion.StateRunning,
			})
		case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
			writeJSON(w, http.StatusServiceUnavailable, errorResponse{Error: "service shutting down"})
		default:
			logger.Error("Start ingestion", "error", err)
			writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "could not start ingestion"})
		}
	})
	mux.HandleFunc("GET /status", func(w http.ResponseWriter, _ *http.Request) {
		status := service.Status()
		response := statusResponse{
			State:     status.State,
			Finished:  status.State.Finished(),
			Processed: status.Progress.Processed,
			Malformed: status.Progress.Malformed,
		}
		writeJSON(w, http.StatusOK, response)
	})
	mux.HandleFunc("GET /top-senders", func(w http.ResponseWriter, _ *http.Request) {
		senders, state := service.TopSenders()
		if state != ingestion.StateCompleted {
			writeJSON(w, http.StatusConflict, errorResponse{
				Error: "rankings require a completed ingestion",
				State: state,
			})
			return
		}

		response := make([]senderResponse, len(senders))
		for i, entry := range senders {
			response[i] = senderResponse{Sender: entry.Sender, Count: entry.Count}
		}
		writeJSON(w, http.StatusOK, response)
	})
	return mux
}
