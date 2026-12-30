package ingestion

import (
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

func TestReadSenderPreservesHeaderValue(t *testing.T) {
	const message = "Subject: Example\r\nFrom: Alice <A..B@example.test>\r\n\r\nBody"
	got, err := readSender(strings.NewReader(message))
	if err != nil {
		t.Fatal(err)
	}
	if want := "Alice <A..B@example.test>"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestReadSenderMissingHeader(t *testing.T) {
	const message = "Subject: Forwarded\n\nFrom: quoted@example.test\n"
	got, err := readSender(strings.NewReader(message))
	if err != nil {
		t.Fatal(err)
	}
	if got != "" {
		t.Errorf("expected no sender, got %q", got)
	}
}

func TestReadSenderMalformedHeader(t *testing.T) {
	_, err := readSender(strings.NewReader("invalid header\n\n"))
	if !errors.Is(err, errMalformedHeader) {
		t.Fatalf("got %v, want errMalformedHeader", err)
	}
}

func TestReadSenderPreservesReadError(t *testing.T) {
	want := errors.New("download interrupted")
	_, err := readSender(iotest.ErrReader(want))
	if !errors.Is(err, want) {
		t.Fatalf("got %v, want original read error", err)
	}
}

func TestReadSenderDoesNotRequireBody(t *testing.T) {
	headers := strings.NewReader("From: alice@example.test\n\n")
	body := iotest.ErrReader(errors.New("body unavailable"))
	got, err := readSender(io.MultiReader(headers, body))
	if err != nil {
		t.Fatal(err)
	}
	if got != "alice@example.test" {
		t.Errorf("unexpected sender %q", got)
	}
}

func TestReadSenderHeaderBoundary(t *testing.T) {
	const prefix = "From: alice@example.test\r\nSubject: "
	const end = "\r\n\r\n"
	padding := strings.Repeat("x", maxHeaderBytes-len(prefix)-len(end))

	got, err := readSender(strings.NewReader(prefix + padding + end))
	if err != nil || got != "alice@example.test" {
		t.Fatalf("header at limit: got %q, %v", got, err)
	}
	_, err = readSender(strings.NewReader(prefix + padding + "x" + end))
	if !errors.Is(err, errMalformedHeader) {
		t.Fatalf("one byte over limit: got %v, want malformed header", err)
	}
}

func TestReadSenderStopsBeforeReadingEntireLongLine(t *testing.T) {
	input := strings.NewReader("From: " + strings.Repeat("x", 2*maxHeaderBytes))
	got, err := readSender(input)
	if got != "" || !errors.Is(err, errMalformedHeader) {
		t.Fatalf("got sender length %d and error %v, want no sender and malformed header", len(got), err)
	}
	if read := input.Size() - int64(input.Len()); read > maxHeaderBytes {
		t.Errorf("read %d bytes, limit is %d", read, maxHeaderBytes)
	}
}
