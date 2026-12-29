package ingestion

import (
	"context"
	"fmt"
	"io"
	"net/http"
)

// openDataset opens the remote dataset as a compressed stream.
// The caller must close the returned stream.
func openDataset(ctx context.Context, client *http.Client, url string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("create dataset request: %w", err)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("open dataset: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("open dataset: unexpected HTTP status %s", resp.Status)
	}

	return resp.Body, nil
}
