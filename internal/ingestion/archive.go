package ingestion

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
)

// walkArchive calls visit once per regular file. The file reader is valid
// only during the call. The caller retains ownership of src.
func walkArchive(src io.Reader, visit func(io.Reader) error) error {
	gz, err := gzip.NewReader(src)
	if err != nil {
		return fmt.Errorf("open gzip stream: %w", err)
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("read tar entry: %w", err)
		}
		if header.Typeflag != tar.TypeReg {
			continue
		}
		if err := visit(tr); err != nil {
			return fmt.Errorf("process %q: %w", header.Name, err)
		}
	}

	// Tar can end before gzip has verified its checksum.
	if _, err := io.Copy(io.Discard, gz); err != nil {
		return fmt.Errorf("finish gzip stream: %w", err)
	}
	return nil
}
