package pdfmerger_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/momotombodevs/laravel-go/pdfmerger"
)

func TestParsePagesReadsAllListsAndRanges(t *testing.T) {
	every := []string{"A p1", "A p2", "A p3", "A p4", "A p5"}
	tests := []struct {
		text string
		want []string
	}{
		{"all", every},
		{" ALL ", every},
		{"4", []string{"A p4"}},
		{"1, 3", []string{"A p1", "A p3"}},
		{"3,1", []string{"A p3", "A p1"}},
		{"1-3, 5", []string{"A p1", "A p2", "A p3", "A p5"}},
		{" 2 - 3 ,, 5 ", []string{"A p2", "A p3", "A p5"}},
		{"5-5", []string{"A p5"}},
	}
	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			pages, err := pdfmerger.ParsePages(tt.text)
			if err != nil {
				t.Fatal(err)
			}
			ctx := newApp(t).Context()

			merged, err := pdfmerger.From(ctx).Merge(ctx, pdfmerger.Bytes(pdf("A", 5), pages))
			if err != nil {
				t.Fatal(err)
			}

			if got := pageTexts(t, merged.Bytes()); !slices.Equal(got, tt.want) {
				t.Errorf("pages = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParsePagesRejectsTextThatIsNotAPageSelection(t *testing.T) {
	for _, text := range []string{
		"", " ", ",", "one", "3-1", "1,,x", "-2", "0", "1-0", "+3", "1-", "1-2-3", "2.5", "1;3", "1 3",
		"99999999999999999999999",
		strings.Repeat("1,", 513),
	} {
		t.Run(text, func(t *testing.T) {
			if _, err := pdfmerger.ParsePages(text); !errors.Is(err, pdfmerger.ErrInvalidPages) {
				t.Errorf("ParsePages(%q) err = %v, want ErrInvalidPages", text, err)
			}
		})
	}
}

func TestParsePagesAcceptsTextUpTo1024Bytes(t *testing.T) {
	if _, err := pdfmerger.ParsePages(strings.Repeat("1,", 512)); err != nil {
		t.Errorf("err = %v, want nil", err)
	}
}
