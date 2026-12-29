package ingestion

import (
	"bytes"
	"maps"
	"slices"
	"testing"
)

func TestCountSenders(t *testing.T) {
	data := testArchive(t,
		"From: a@example.test\n\nFirst",
		"Subject: No sender\n\nBody",
		"From: a@example.test\n\nFirst",
		"From: A@example.test\n\nLast",
	)
	var progress []int
	counts, err := countSenders(bytes.NewReader(data), func(n int) {
		progress = append(progress, n)
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"a@example.test": 2, "A@example.test": 1}
	if !maps.Equal(counts, want) {
		t.Errorf("got %v, want %v", counts, want)
	}
	if !slices.Equal(progress, []int{1, 2, 3, 4}) {
		t.Errorf("got progress %v, want [1 2 3 4]", progress)
	}
}

func TestCountSendersDiscardsPartialResults(t *testing.T) {
	data := testArchive(t, "From: a@example.test\n\nFirst", "invalid header\n\n")
	processed := 0
	counts, err := countSenders(bytes.NewReader(data), func(n int) {
		processed = n
	})
	if err == nil || counts != nil || processed != 1 {
		t.Errorf("want error, no counts and one processed message, got %v, %v, %d", err, counts, processed)
	}
}
