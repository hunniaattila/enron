package ingestion

import (
	"errors"
	"io"
)

// Progress tracks processed files, including those with malformed headers.
type Progress struct {
	Processed int
	Malformed int
}

// countSenders reports progress after each file and returns sender counts
// only after the entire archive has been read successfully.
func countSenders(src io.Reader, reportProgress func(Progress)) (map[string]int, error) {
	counts := make(map[string]int)
	var progress Progress

	err := walkArchive(src, func(file io.Reader) error {
		sender, err := readSender(file)
		switch {
		case errors.Is(err, errMalformedHeader):
			progress.Malformed++
		case err != nil:
			return err
		case sender != "":
			counts[sender]++
		}
		progress.Processed++
		reportProgress(progress)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return counts, nil
}
