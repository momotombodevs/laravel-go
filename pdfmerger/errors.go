package pdfmerger

import (
	"errors"
	"fmt"
)

var (
	// ErrNothingToMerge is returned by Merge and DuplexMerge when they are
	// given no documents.
	ErrNothingToMerge = errors.New("no documents to merge")

	// ErrInvalidPages reports a page selection that can't be parsed, lists no
	// pages, or has a range that runs backwards.
	ErrInvalidPages = errors.New("invalid page selection")

	// ErrUnreadable reports a document that can't be read as a PDF, including
	// an encrypted PDF that needs a password to open.
	ErrUnreadable = errors.New("not a readable PDF")

	// ErrTooLarge reports a document larger than Config.MaxFileSize.
	ErrTooLarge = errors.New("PDF too large")
)

// PageError reports a selected page that a document does not have.
type PageError struct {
	// Page is the selected page, counted from 1.
	Page int

	// PageCount is how many pages the document has.
	PageCount int
}

// Error describes the missing page.
func (e *PageError) Error() string {
	return fmt.Sprintf("page %d does not exist in a document of %d pages", e.Page, e.PageCount)
}
