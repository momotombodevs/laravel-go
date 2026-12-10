package zipstream

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
)

func writeZip(w io.Writer, entries []entry, method uint16, fill func(dst io.Writer, e entry) error) error {
	archive := zip.NewWriter(w)
	for _, e := range entries {
		dst, err := archive.CreateHeader(&zip.FileHeader{Name: e.name, Method: method, Modified: e.modified})
		if err != nil {
			return fmt.Errorf("zipstream: adding %s: %w", e.name, err)
		}
		if err := fill(dst, e); err != nil {
			return err
		}
	}

	return archive.Close()
}

// copyEntry copies exactly the size e had when the zip checked it, so the
// bytes sent match the Content-Length that predictSize announced.
func copyEntry(ctx context.Context, dst io.Writer, e entry) error {
	src, err := e.open(ctx)
	if err != nil {
		return fmt.Errorf("zipstream: opening %s: %w", e.name, err)
	}
	defer src.Close()

	copied, err := io.CopyN(dst, src, e.size)
	if errors.Is(err, io.EOF) {
		return fmt.Errorf("zipstream: %s shrank from %d to %d bytes while the zip was written: %w", e.name, e.size, copied, io.ErrUnexpectedEOF)
	}
	if err != nil {
		return fmt.Errorf("zipstream: copying %s: %w", e.name, err)
	}

	return nil
}

// The headers plus the files' sizes are exact only below 4 GiB: past it,
// zip64 records whose length depends on sizes and offsets join the zip.
func predictSize(entries []entry) (int64, bool) {
	var headers byteCounter
	if err := writeZip(&headers, entries, zip.Store, func(io.Writer, entry) error { return nil }); err != nil {
		return 0, false
	}

	size := int64(headers)
	for _, e := range entries {
		size += e.size
	}

	return size, size < math.MaxUint32
}

type byteCounter int64

func (c *byteCounter) Write(p []byte) (int, error) {
	*c += byteCounter(len(p))

	return len(p), nil
}
