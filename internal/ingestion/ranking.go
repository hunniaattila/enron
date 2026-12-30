package ingestion

import (
	"cmp"
	"slices"
)

// SenderCount pairs a From header value with its message count.
type SenderCount struct {
	Sender string
	Count  int
}

func topSenders(counts map[string]int) []SenderCount {
	ranked := make([]SenderCount, 0, len(counts))
	for sender, count := range counts {
		ranked = append(ranked, SenderCount{Sender: sender, Count: count})
	}

	slices.SortFunc(ranked, func(a, b SenderCount) int {
		if a.Count != b.Count {
			return cmp.Compare(b.Count, a.Count)
		}
		return cmp.Compare(a.Sender, b.Sender)
	})

	const limit = 10
	if len(ranked) > limit {
		// Keep only the winners alive when the service stores the result.
		return slices.Clone(ranked[:limit])
	}
	return ranked
}
