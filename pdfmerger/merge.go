package pdfmerger

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"io"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// Merge merges the selected pages of each document, in the order given, into
// one PDF. An error names the document that caused it: its path, or its
// position for Bytes, such as "document 2".
func (m *Merger) Merge(ctx context.Context, documents ...Document) (*PDF, error) {
	return m.merge(ctx, documents, false)
}

// DuplexMerge merges like Merge, and adds a blank page, the size of the page
// before it, after each document but the last that ends on an odd page, so
// every document starts on a new sheet when printed on both sides. The
// equivalent of duplexMerge in PHP.
func (m *Merger) DuplexMerge(ctx context.Context, documents ...Document) (*PDF, error) {
	return m.merge(ctx, documents, true)
}

func (m *Merger) merge(ctx context.Context, documents []Document, duplex bool) (*PDF, error) {
	if len(documents) == 0 {
		return nil, fmt.Errorf("pdfmerger: %w", ErrNothingToMerge)
	}

	parts := make([]io.ReadSeeker, len(documents))
	pageCount := 0
	for i, document := range documents {
		part, pages, err := m.collect(ctx, document, duplex && i < len(documents)-1)
		if err != nil {
			return nil, fmt.Errorf("pdfmerger: %s: %w", cmp.Or(document.name, fmt.Sprintf("document %d", i+1)), err)
		}
		parts[i] = bytes.NewReader(part)
		pageCount += pages
	}

	var merged bytes.Buffer
	if err := api.MergeRaw(ctx, parts, &merged, false, stateless(model.MERGECREATE)); err != nil {
		return nil, fmt.Errorf("pdfmerger: merge: %w", err)
	}

	return &PDF{content: merged.Bytes(), pageCount: pageCount, fileName: m.cfg.FileName}, nil
}

func (m *Merger) collect(ctx context.Context, document Document, padToEven bool) (part []byte, pageCount int, err error) {
	content, err := document.read(ctx, m.cfg.MaxFileSize)
	if err != nil {
		return nil, 0, err
	}

	source, err := api.ReadValidateAndOptimize(ctx, bytes.NewReader(content), stateless(model.COLLECT), nil)
	if err != nil {
		if ctx.Err() != nil {
			return nil, 0, ctx.Err()
		}
		return nil, 0, fmt.Errorf("%w: %w", ErrUnreadable, err)
	}

	numbers, err := document.pages.resolve(source.PageCount)
	if err != nil {
		return nil, 0, err
	}

	selected, err := pdfcpu.ExtractPages(ctx, source, numbers, false)
	if err != nil {
		return nil, 0, fmt.Errorf("extract pages: %w", err)
	}

	pageCount = len(numbers)
	if padToEven && pageCount%2 == 1 {
		// Without a size, pdfcpu sizes the blank page from the page tree
		// rather than from the page before it.
		sizes, err := source.PageDims(ctx)
		if err != nil {
			return nil, 0, fmt.Errorf("read page sizes: %w", err)
		}
		lastPage := numbers[len(numbers)-1]
		if err := selected.InsertBlankPages(ctx, types.IntSet{pageCount: true}, &sizes[lastPage-1], false); err != nil {
			return nil, 0, fmt.Errorf("add blank page: %w", err)
		}
		pageCount++
	}

	var out bytes.Buffer
	if err := api.WriteContext(ctx, selected, &out); err != nil {
		return nil, 0, fmt.Errorf("write selected pages: %w", err)
	}

	return out.Bytes(), pageCount, nil
}

// stateless returns a pdfcpu configuration for cmd that never touches disk:
// pdfcpu's default configuration creates a config directory in the user's
// home on first use, which a server must not do.
func stateless(cmd model.CommandMode) *model.Configuration {
	conf := model.NewStatelessConfiguration()
	conf.Cmd = cmd

	return conf
}
