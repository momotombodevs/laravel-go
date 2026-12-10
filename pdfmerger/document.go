package pdfmerger

import (
	"context"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"

	"go.laravel.com/storage"
)

// Document is a PDF to merge and the pages to take from it. Path, Bytes, and
// Disk build one.
type Document struct {
	name  string
	pages Pages
	read  func(ctx context.Context, limit int64) ([]byte, error)
}

// Path is the PDF file at path, relative to the working directory. The
// equivalent of addPDF in PHP. Never build path from request input: read
// users' files with Disk, which rejects paths that leave the disk.
func Path(path string, pages Pages) Document {
	return Document{name: path, pages: pages, read: func(_ context.Context, limit int64) ([]byte, error) {
		file, err := os.Open(filepath.Clean(path))
		if err != nil {
			return nil, err
		}
		defer file.Close()

		return readAtMost(file, limit)
	}}
}

// Bytes is a PDF held in memory, such as one that a PDF renderer generated.
// The equivalent of addString in PHP.
func Bytes(content []byte, pages Pages) Document {
	return Document{pages: pages, read: func(context.Context, int64) ([]byte, error) {
		return content, nil
	}}
}

// Disk is the PDF at path on a storage disk, such as storage.Use("s3"). A
// path that starts with / or contains a .. segment fails with an error that
// matches fs.ErrInvalid.
func Disk(disk *storage.Disk, path string, pages Pages) Document {
	return Document{name: path, pages: pages, read: func(ctx context.Context, limit int64) ([]byte, error) {
		file, err := disk.ReadStream(ctx, path)
		if err != nil {
			return nil, err
		}
		defer file.Close()

		return readAtMost(file, limit)
	}}
}

func readAtMost(r io.Reader, limit int64) ([]byte, error) {
	content, err := io.ReadAll(io.LimitReader(r, min(limit, math.MaxInt64-1)+1))
	if err != nil {
		return nil, err
	}
	if int64(len(content)) > limit {
		return nil, fmt.Errorf("%w: over %d bytes", ErrTooLarge, limit)
	}

	return content, nil
}
