package ingestion

import (
	"context"
	"errors"
)

// ErrAlreadyRunning means the current run is still in progress.
var ErrAlreadyRunning = errors.New("ingestion already running")

// Start launches ingestion using the application lifetime context.
func (s *Service) Start(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !s.begin() {
		return ErrAlreadyRunning
	}

	go func() {
		results, err := s.ingest(ctx)
		if err != nil && !errors.Is(err, context.Canceled) {
			s.logger.Error("Ingestion failed", "error", err)
		}
		s.finish(results, err)
	}()
	return nil
}

func (s *Service) ingest(ctx context.Context) ([]SenderCount, error) {
	stream, err := openDataset(ctx, s.client, s.url)
	if err != nil {
		return nil, err
	}
	defer stream.Close()

	counts, err := countSenders(stream, s.reportProgress)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return topSenders(counts), nil
}

// Wait returns when the current run ends or ctx expires. Check Status for
// the outcome. Cancelling this wait leaves the worker running.
func (s *Service) Wait(ctx context.Context) error {
	s.mu.Lock()
	done := s.done
	s.mu.Unlock()

	if done == nil {
		return nil
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
