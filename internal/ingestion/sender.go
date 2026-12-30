package ingestion

import (
	"errors"
	"fmt"
	"io"
	"net/mail"
)

var errMalformedHeader = errors.New("malformed email header")

// readSender returns the first From value, or "" if it is missing.
func readSender(r io.Reader) (string, error) {
	src := &headerReader{source: r}
	msg, err := mail.ReadMessage(src)
	if src.readErr != nil {
		return "", fmt.Errorf("read email headers: %w", src.readErr)
	}
	if err != nil {
		return "", errMalformedHeader
	}

	// Some dataset addresses contain consecutive dots, which ParseAddress rejects.
	return msg.Header.Get("From"), nil
}

// headerReader distinguishes source failures from net/mail parsing errors.
type headerReader struct {
	source  io.Reader
	readErr error
}

func (r *headerReader) Read(p []byte) (int, error) {
	n, err := r.source.Read(p)
	if err != nil && err != io.EOF {
		r.readErr = err
	}
	return n, err
}
