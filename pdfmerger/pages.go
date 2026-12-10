package pdfmerger

import (
	"fmt"
	"strconv"
	"strings"
)

// maxSelectionLength bounds the text ParsePages accepts, since a selection may
// come from a request.
const maxSelectionLength = 1024

// Pages selects pages of a document, counted from 1, in the order they go
// into the merged PDF. A page may be selected more than once, but a selection
// takes at most as many pages as the document has, so a selection from a
// request can't multiply a document in memory. The zero value selects every
// page.
type Pages struct {
	// spans is nil to select every page. An empty, non-nil list selects no
	// pages, which merging reports as ErrInvalidPages.
	spans []span
}

type span struct {
	first, last int
}

// All selects every page of a document, in the document's own order. The
// equivalent of 'all' in PHP.
func All() Pages {
	return Pages{}
}

// PageList selects the listed pages, in the listed order, such as
// PageList(3, 1) for page 3 and then page 1.
func PageList(numbers ...int) Pages {
	spans := make([]span, 0, len(numbers))
	for _, number := range numbers {
		spans = append(spans, span{number, number})
	}

	return Pages{spans: spans}
}

// PageRange selects the pages from first to last, such as PageRange(2, 5) for
// pages 2, 3, 4, and 5.
func PageRange(first, last int) Pages {
	return Pages{spans: []span{{first, last}}}
}

// ParsePages reads a page selection written as text: "all", a list such as
// "1, 3", a range such as "2-5", or a mix such as "1-3, 7". For anything else,
// including text longer than 1024 bytes, it returns an error that matches
// ErrInvalidPages, so it can check a selection that comes from a request.
func ParsePages(text string) (Pages, error) {
	if len(text) > maxSelectionLength {
		return Pages{}, fmt.Errorf("pdfmerger: %w: longer than %d bytes", ErrInvalidPages, maxSelectionLength)
	}

	text = strings.TrimSpace(text)
	if strings.EqualFold(text, "all") {
		return All(), nil
	}

	invalid := fmt.Errorf(`pdfmerger: %w %q: use "all", "1, 3" or "2-5"`, ErrInvalidPages, text)
	var spans []span
	for part := range strings.SplitSeq(text, ",") {
		if strings.TrimSpace(part) == "" {
			continue
		}

		start, end, isRange := strings.Cut(part, "-")
		first, ok := pageNumber(start)
		if !ok {
			return Pages{}, invalid
		}
		last := first
		if isRange {
			if last, ok = pageNumber(end); !ok || last < first {
				return Pages{}, invalid
			}
		}
		spans = append(spans, span{first, last})
	}
	if len(spans) == 0 {
		return Pages{}, invalid
	}

	return Pages{spans: spans}, nil
}

func pageNumber(text string) (int, bool) {
	text = strings.TrimSpace(text)
	if text == "" || strings.ContainsFunc(text, func(r rune) bool { return r < '0' || r > '9' }) {
		return 0, false
	}
	number, err := strconv.Atoi(text)

	return number, err == nil && number >= 1
}

func (p Pages) resolve(pageCount int) ([]int, error) {
	if p.spans == nil {
		numbers := make([]int, pageCount)
		for i := range numbers {
			numbers[i] = i + 1
		}

		return numbers, nil
	}
	if len(p.spans) == 0 {
		return nil, fmt.Errorf("%w: no pages listed", ErrInvalidPages)
	}

	var numbers []int
	for _, s := range p.spans {
		switch {
		case s.first > s.last:
			return nil, fmt.Errorf("%w: the range %d-%d runs backwards", ErrInvalidPages, s.first, s.last)
		case s.first < 1:
			return nil, &PageError{Page: s.first, PageCount: pageCount}
		case s.last > pageCount:
			return nil, &PageError{Page: max(s.first, pageCount+1), PageCount: pageCount}
		case len(numbers)+s.last-s.first+1 > pageCount:
			return nil, fmt.Errorf("%w: it selects more pages than the document's %d", ErrInvalidPages, pageCount)
		}
		for number := s.first; number <= s.last; number++ {
			numbers = append(numbers, number)
		}
	}

	return numbers, nil
}
