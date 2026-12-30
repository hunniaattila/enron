package ingestion

import (
	"bytes"
	"errors"
	"io"
	"maps"
	"slices"
	"testing"
)

func TestCountSenders(t *testing.T) {
	data := testArchive(t,
		"From: a@example.test\n\nFirst",
		"Subject: No sender\n\nBody",
		"invalid header\n\n",
		"From: a@example.test\n\nFirst",
		"From: A@example.test\n\nLast",
	)
	var updates []Progress
	counts, err := countSenders(bytes.NewReader(data), func(p Progress) {
		updates = append(updates, p)
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"a@example.test": 2, "A@example.test": 1}
	if !maps.Equal(counts, want) {
		t.Errorf("got %v, want %v", counts, want)
	}
	wantUpdates := []Progress{
		{Processed: 1},
		{Processed: 2},
		{Processed: 3, Malformed: 1},
		{Processed: 4, Malformed: 1},
		{Processed: 5, Malformed: 1},
	}
	if !slices.Equal(updates, wantUpdates) {
		t.Errorf("got progress %v, want %v", updates, wantUpdates)
	}
}

func TestCountSendersDiscardsPartialResults(t *testing.T) {
	data := testArchive(t, "From: a@example.test\n\nFirst")
	truncated := data[:len(data)-1]
	var last Progress
	counts, err := countSenders(bytes.NewReader(truncated), func(p Progress) {
		last = p
	})
	if !errors.Is(err, io.ErrUnexpectedEOF) || counts != nil || last != (Progress{Processed: 1}) {
		t.Errorf("want truncated archive error, no counts and one processed message, got %v, %v, %+v", err, counts, last)
	}
}
