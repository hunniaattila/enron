package ingestion

import (
	"slices"
	"testing"
)

func TestTopSendersOrdersByCountThenSender(t *testing.T) {
	counts := map[string]int{
		"a@example.test": 2,
		"A@example.test": 2,
		"z@example.test": 5,
	}
	want := []SenderCount{
		{Sender: "z@example.test", Count: 5},
		{Sender: "A@example.test", Count: 2},
		{Sender: "a@example.test", Count: 2},
	}
	if got := topSenders(counts); !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestTopSendersBreaksTieAtCutoff(t *testing.T) {
	counts := map[string]int{"alice@example.test": 1, "bob@example.test": 1}
	for _, name := range []string{"c", "d", "e", "f", "g", "h", "i", "j", "k"} {
		counts[name+"@example.test"] = 2
	}

	got := topSenders(counts)
	if len(got) != 10 {
		t.Fatalf("got %d senders, want 10", len(got))
	}
	if got[9].Sender != "alice@example.test" {
		t.Errorf("got %q in tenth place, want alice@example.test", got[9].Sender)
	}
}

func TestTopSendersEmpty(t *testing.T) {
	if got := topSenders(map[string]int{}); len(got) != 0 {
		t.Errorf("expected no senders, got %v", got)
	}
}
