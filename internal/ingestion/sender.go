package ingestion

import (
	"fmt"
	"io"
	"net/mail"
)

// readSender returns the first From value, or "" if it is missing.
func readSender(r io.Reader) (string, error) {
	msg, err := mail.ReadMessage(r)
	if err != nil {
		return "", fmt.Errorf("read email headers: %w", err)
	}

	// Some dataset addresses contain consecutive dots, which ParseAddress rejects.
	return msg.Header.Get("From"), nil
}
