package pdfmerger

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go.laravel.com/storage"
	"go.laravel.com/web"
)

// PDF is a merged document, ready to save, store on a disk, download, or show
// in the browser.
type PDF struct {
	content   []byte
	pageCount int
	fileName  string
}

// Bytes returns the merged document. The equivalent of output in PHP.
func (p *PDF) Bytes() []byte {
	return p.content
}

// PageCount returns how many pages the merged document has.
func (p *PDF) PageCount() int {
	return p.pageCount
}

// Save writes the merged document to the file at path, relative to the
// working directory, and creates the file's directory when it is missing.
// The file is readable by its owner only, since merged documents are often
// private. The equivalent of save in PHP.
func (p *PDF) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("pdfmerger: save: %w", err)
	}
	if err := os.WriteFile(path, p.content, 0o600); err != nil {
		return fmt.Errorf("pdfmerger: save: %w", err)
	}

	return nil
}

// SaveToDisk writes the merged document to path on a storage disk, such as
// storage.Use("s3").
func (p *PDF) SaveToDisk(ctx context.Context, disk *storage.Disk, path string) error {
	if err := disk.Put(ctx, path, p.content); err != nil {
		return fmt.Errorf("pdfmerger: save to disk: %w", err)
	}

	return nil
}

// Download returns a response that makes the browser save the merged
// document as name, or as Config.FileName when name is "". The equivalent of
// download in PHP.
func (p *PDF) Download(name string) *web.Response {
	return web.Attachment(cmp.Or(name, p.fileName), bytes.NewReader(p.content)).
		WithHeader("Content-Type", "application/pdf")
}

// Inline returns a response that shows the merged document in the browser,
// named name, or Config.FileName when name is "". The equivalent of stream
// in PHP.
func (p *PDF) Inline(name string) *web.Response {
	res := p.Download(name)
	disposition := strings.TrimPrefix(res.Header.Get("Content-Disposition"), "attachment")

	return res.WithHeader("Content-Disposition", "inline"+disposition)
}
