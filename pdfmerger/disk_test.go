package pdfmerger_test

import (
	"errors"
	"io/fs"
	"slices"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/storage"

	"github.com/momotombodevs/laravel-go/pdfmerger"
)

func TestMergeReadsFromAndSavesToStorageDisks(t *testing.T) {
	client := newApp(t, laraveltest.FakeDisk("local"))
	ctx := client.Context()
	if err := client.Disk("local").Put(ctx, "invoices/1.pdf", pdf("Invoice", 2)); err != nil {
		t.Fatal(err)
	}
	if err := client.Disk("local").Put(ctx, "annexes/1.pdf", pdf("Annex", 4)); err != nil {
		t.Fatal(err)
	}

	merged, err := pdfmerger.From(ctx).Merge(ctx,
		pdfmerger.Disk(storage.Use("local"), "invoices/1.pdf", pdfmerger.All()),
		pdfmerger.Disk(storage.Use("local"), "annexes/1.pdf", pdfmerger.PageList(1, 4)),
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := merged.SaveToDisk(ctx, storage.Use("local"), "case-files/1.pdf"); err != nil {
		t.Fatal(err)
	}

	client.Disk("local").AssertExists("case-files/1.pdf")
	stored, err := client.Disk("local").Get(ctx, "case-files/1.pdf")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Invoice p1", "Invoice p2", "Annex p1", "Annex p4"}
	if got := pageTexts(t, stored); !slices.Equal(got, want) {
		t.Errorf("stored pages = %q, want %q", got, want)
	}
}

func TestDiskDocumentsMustExistOnTheDisk(t *testing.T) {
	tests := []struct {
		path string
		want error
	}{
		{"missing.pdf", fs.ErrNotExist},
		{"../secret.pdf", fs.ErrInvalid},
		{"invoices/../../secret.pdf", fs.ErrInvalid},
		{"/etc/hosts", fs.ErrInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			ctx := newApp(t, laraveltest.FakeDisk("local")).Context()

			_, err := pdfmerger.From(ctx).Merge(ctx, pdfmerger.Disk(storage.Use("local"), tt.path, pdfmerger.All()))

			if !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
		})
	}
}
