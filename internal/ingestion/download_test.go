package ingestion

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
)

const datasetURL = "https://example.test/dataset.tar.gz"

func TestOpenDatasetTransfersBody(t *testing.T) {
	body := &trackedBody{Reader: strings.NewReader("archive")}
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.Method != http.MethodGet || req.URL.String() != datasetURL {
			t.Errorf("unexpected request: %s %s", req.Method, req.URL)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: body}, nil
	})}

	stream, err := openDataset(t.Context(), client, datasetURL)
	if err != nil {
		t.Fatal(err)
	}
	if body.closed || body.Len() != len("archive") {
		t.Error("openDataset closed or consumed the body before returning it")
	}
	if err := stream.Close(); err != nil {
		t.Fatal(err)
	}
	if !body.closed {
		t.Error("closing the stream did not close the response body")
	}
}

func TestOpenDatasetRejectsPartialContent(t *testing.T) {
	body := &trackedBody{Reader: strings.NewReader("partial")}
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusPartialContent, Status: "206 Partial Content", Body: body}, nil
	})}

	stream, err := openDataset(t.Context(), client, datasetURL)
	if err == nil || stream != nil || !body.closed {
		t.Errorf("expected an error, no stream and a closed body, got %v, %v, closed=%t", err, stream, body.closed)
	}
}

func TestOpenDatasetCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return nil, req.Context().Err()
	})}

	if _, err := openDataset(ctx, client, datasetURL); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

type trackedBody struct {
	*strings.Reader
	closed bool
}

func (b *trackedBody) Close() error {
	b.closed = true
	return nil
}
