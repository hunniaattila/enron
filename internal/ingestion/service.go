package ingestion

import (
	"slices"
	"sync"
)

// State describes the current ingestion run.
type State string

const (
	StateIdle      State = "idle"
	StateRunning   State = "running"
	StateCompleted State = "completed"
	StateFailed    State = "failed"
)

// Finished reports whether the run ended, regardless of its outcome.
func (s State) Finished() bool {
	return s == StateCompleted || s == StateFailed
}

// Status is a snapshot of a run and its progress.
type Status struct {
	State    State
	Progress Progress
}

// Service coordinates one ingestion at a time within this process.
type Service struct {
	mu      sync.Mutex
	status  Status
	results []SenderCount
}

// NewService creates an idle ingestion service.
func NewService() *Service {
	return &Service{status: Status{State: StateIdle}}
}

// begin reserves the run before the caller launches a worker.
func (s *Service) begin() bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.status.State == StateRunning {
		return false
	}
	s.status = Status{State: StateRunning}
	s.results = nil
	return true
}

func (s *Service) reportProgress(p Progress) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.status.Progress = p
}

// finish takes ownership of the worker's results and publishes the outcome.
func (s *Service) finish(results []SenderCount, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err != nil {
		s.status.State = StateFailed
		return
	}
	s.results = results
	s.status.State = StateCompleted
}

// Status returns a consistent snapshot of state and progress.
func (s *Service) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.status
}

// TopSenders returns a copy of the rankings and the state from the same run.
func (s *Service) TopSenders() ([]SenderCount, State) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.Clone(s.results), s.status.State
}
