package ingestion

import "io"

// countSenders reports progress after each parsed message and returns
// sender counts only after the entire archive has been read successfully.
func countSenders(src io.Reader, reportProgress func(int)) (map[string]int, error) {
	counts := make(map[string]int)
	processed := 0

	err := walkArchive(src, func(file io.Reader) error {
		sender, err := readSender(file)
		if err != nil {
			return err
		}
		if sender != "" {
			counts[sender]++
		}
		processed++
		reportProgress(processed)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return counts, nil
}
