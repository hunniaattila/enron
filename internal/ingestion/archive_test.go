package ingestion

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"slices"
	"testing"
)

func TestWalkArchiveVisitsRegularFiles(t *testing.T) {
	want := []string{"From: a@example.test\n\nFirst", "From: b@example.test\n\nSecond"}
	var messages []string
	err := walkArchive(bytes.NewReader(testArchive(t, want...)), func(file io.Reader) error {
		data, err := io.ReadAll(file)
		if err != nil {
			return err
		}
		messages = append(messages, string(data))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(messages, want) {
		t.Errorf("got %q, want %q", messages, want)
	}
}

func TestWalkArchiveStopsOnVisitorError(t *testing.T) {
	want := errors.New("processing failed")
	calls := 0
	err := walkArchive(bytes.NewReader(testArchive(t, "first", "second")), func(io.Reader) error {
		calls++
		return want
	})
	if !errors.Is(err, want) || calls != 1 {
		t.Errorf("got %v after %d calls, want visitor error after one call", err, calls)
	}
}

func TestWalkArchiveRejectsTruncatedGzip(t *testing.T) {
	data := testArchive(t, "message")
	truncated := data[:len(data)-1]
	err := walkArchive(bytes.NewReader(truncated), func(io.Reader) error { return nil })
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("got %v, want io.ErrUnexpectedEOF", err)
	}
}

func testArchive(t *testing.T, messages ...string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)

	if err := tw.WriteHeader(&tar.Header{Name: "maildir/", Typeflag: tar.TypeDir}); err != nil {
		t.Fatal(err)
	}
	for i, body := range messages {
		name := fmt.Sprintf("maildir/%d", i+1)
		header := &tar.Header{Name: name, Typeflag: tar.TypeReg, Size: int64(len(body))}
		if err := tw.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(tw, body); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
