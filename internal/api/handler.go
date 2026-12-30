package api

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/hunniaattila/enron/internal/ingestion"
)

// IngestionService provides the operations used by the HTTP routes.
type IngestionService interface {
	Status() ingestion.Status
}

type statusResponse struct {
	State     ingestion.State `json:"state"`
	Finished  bool            `json:"finished"`
	Processed int             `json:"processed"`
	Malformed int             `json:"malformed"`
}

// NewHandler registers the service's HTTP routes.
func NewHandler(service IngestionService, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("GET /status", func(w http.ResponseWriter, _ *http.Request) {
		status := service.Status()
		response := statusResponse{
			State:     status.State,
			Finished:  status.State.Finished(),
			Processed: status.Progress.Processed,
			Malformed: status.Progress.Malformed,
		}

		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if err := json.NewEncoder(w).Encode(response); err != nil {
			logger.Error("Write status response", "error", err)
		}
	})
	return mux
}
