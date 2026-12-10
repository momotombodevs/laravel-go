package pdfmerger_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
	"go.laravel.com/laraveltest"

	"github.com/momotombodevs/laravel-go/pdfmerger"
)

var letter = types.Dim{Width: 612, Height: 792}

func TestMergeTakesEveryPageInTheOrderDocumentsAreGiven(t *testing.T) {
	ctx := newApp(t).Context()

	merged, err := pdfmerger.From(ctx).Merge(ctx,
		pdfmerger.Bytes(pdf("A", 2), pdfmerger.All()),
		pdfmerger.Bytes(pdf("B", 3), pdfmerger.All()),
	)
	if err != nil {
		t.Fatal(err)
	}

	if got := merged.PageCount(); got != 5 {
		t.Errorf("PageCount() = %d, want 5", got)
	}
	want := []string{"A p1", "A p2", "B p1", "B p2", "B p3"}
	if got := pageTexts(t, merged.Bytes()); !slices.Equal(got, want) {
		t.Errorf("pages = %q, want %q", got, want)
	}
}

func TestMergeTakesTheSelectedPagesInTheSelectedOrder(t *testing.T) {
	tests := []struct {
		name  string
		pages pdfmerger.Pages
		want  []string
	}{
		{"all", pdfmerger.All(), []string{"A p1", "A p2", "A p3", "A p4", "A p5"}},
		{"zero value", pdfmerger.Pages{}, []string{"A p1", "A p2", "A p3", "A p4", "A p5"}},
		{"list, with a page twice", pdfmerger.PageList(3, 1, 3), []string{"A p3", "A p1", "A p3"}},
		{"range", pdfmerger.PageRange(2, 4), []string{"A p2", "A p3", "A p4"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := newApp(t).Context()

			merged, err := pdfmerger.From(ctx).Merge(ctx, pdfmerger.Bytes(pdf("A", 5), tt.pages))
			if err != nil {
				t.Fatal(err)
			}

			if got := pageTexts(t, merged.Bytes()); !slices.Equal(got, tt.want) {
				t.Errorf("pages = %q, want %q", got, tt.want)
			}
			if got := merged.PageCount(); got != len(tt.want) {
				t.Errorf("PageCount() = %d, want %d", got, len(tt.want))
			}
		})
	}
}

func TestMergedPagesKeepTheSizeAndFontTheyInherit(t *testing.T) {
	ctx := newApp(t).Context()

	merged, err := pdfmerger.From(ctx).Merge(ctx,
		pdfmerger.Bytes(pdf("A", 2), pdfmerger.PageList(2)),
		pdfmerger.Bytes(pdf("B", 1), pdfmerger.All()),
	)
	if err != nil {
		t.Fatal(err)
	}

	if got, want := pageSizes(t, merged.Bytes()), []types.Dim{letter, letter}; !slices.Equal(got, want) {
		t.Errorf("page sizes = %v, want %v", got, want)
	}
	if got, want := pageFonts(t, merged.Bytes()), []string{"Courier", "Courier"}; !slices.Equal(got, want) {
		t.Errorf("page fonts = %q, want %q", got, want)
	}
}

func TestDuplexMergeStartsEachDocumentOnANewSheet(t *testing.T) {
	tests := []struct {
		name      string
		documents []pdfmerger.Document
		want      []string
	}{
		{
			name: "a blank page after each odd document but the last",
			documents: []pdfmerger.Document{
				pdfmerger.Bytes(pdf("A", 3), pdfmerger.All()),
				pdfmerger.Bytes(pdf("B", 2), pdfmerger.All()),
				pdfmerger.Bytes(pdf("C", 1), pdfmerger.All()),
			},
			want: []string{"A p1", "A p2", "A p3", "", "B p1", "B p2", "C p1"},
		},
		{
			name: "the selected pages decide",
			documents: []pdfmerger.Document{
				pdfmerger.Bytes(pdf("A", 4), pdfmerger.PageList(2)),
				pdfmerger.Bytes(pdf("B", 1), pdfmerger.All()),
			},
			want: []string{"A p2", "", "B p1"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := newApp(t).Context()

			merged, err := pdfmerger.From(ctx).DuplexMerge(ctx, tt.documents...)
			if err != nil {
				t.Fatal(err)
			}

			if got := pageTexts(t, merged.Bytes()); !slices.Equal(got, tt.want) {
				t.Errorf("pages = %q, want %q", got, tt.want)
			}
			if got := merged.PageCount(); got != len(tt.want) {
				t.Errorf("PageCount() = %d, want %d", got, len(tt.want))
			}
			for i, size := range pageSizes(t, merged.Bytes()) {
				if size != letter {
					t.Errorf("page %d size = %v, want the size of the page before it, %v", i+1, size, letter)
				}
			}
		})
	}
}

func TestMergeRejectsPagesTheDocumentDoesNotHave(t *testing.T) {
	tests := []struct {
		name  string
		pages pdfmerger.Pages
		page  int
	}{
		{"past the end", pdfmerger.PageList(1, 3), 3},
		{"a range past the end", pdfmerger.PageRange(1, 9), 3},
		{"page zero", pdfmerger.PageList(0), 0},
		{"a negative page", pdfmerger.PageRange(-1, 1), -1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := newApp(t).Context()

			_, err := pdfmerger.From(ctx).Merge(ctx, pdfmerger.Bytes(pdf("A", 2), tt.pages))

			var pageErr *pdfmerger.PageError
			if !errors.As(err, &pageErr) {
				t.Fatalf("err = %v, want a *PageError", err)
			}
			if pageErr.Page != tt.page || pageErr.PageCount != 2 {
				t.Errorf("PageError = %+v, want page %d of 2", *pageErr, tt.page)
			}
		})
	}
}

func TestMergeErrorsNameTheDocument(t *testing.T) {
	ctx := newApp(t).Context()

	_, err := pdfmerger.From(ctx).Merge(ctx,
		pdfmerger.Bytes(pdf("A", 1), pdfmerger.All()),
		pdfmerger.Bytes(pdf("B", 2), pdfmerger.PageList(3)),
	)

	want := "pdfmerger: document 2: page 3 does not exist in a document of 2 pages"
	if err == nil || err.Error() != want {
		t.Errorf("err = %v, want %q", err, want)
	}
}

func TestMergeRejectsSelectionsWithoutPages(t *testing.T) {
	for name, pages := range map[string]pdfmerger.Pages{
		"an empty list":            pdfmerger.PageList(),
		"a range running backward": pdfmerger.PageRange(3, 1),
	} {
		t.Run(name, func(t *testing.T) {
			ctx := newApp(t).Context()

			_, err := pdfmerger.From(ctx).Merge(ctx, pdfmerger.Bytes(pdf("A", 3), pages))

			if !errors.Is(err, pdfmerger.ErrInvalidPages) {
				t.Errorf("err = %v, want ErrInvalidPages", err)
			}
		})
	}
}

func TestMergeRejectsDocumentsThatAreNotReadablePDFs(t *testing.T) {
	for name, content := range map[string][]byte{
		"not a PDF":                   []byte("not a pdf"),
		"empty":                       nil,
		"a PDF that needs a password": encrypted(t, pdf("A", 1)),
		"a PDF cut off half way":      pdf("A", 2)[:200],
	} {
		t.Run(name, func(t *testing.T) {
			ctx := newApp(t).Context()

			_, err := pdfmerger.From(ctx).Merge(ctx,
				pdfmerger.Bytes(pdf("A", 1), pdfmerger.All()),
				pdfmerger.Bytes(content, pdfmerger.All()),
			)

			if !errors.Is(err, pdfmerger.ErrUnreadable) {
				t.Fatalf("err = %v, want ErrUnreadable", err)
			}
			if want := "pdfmerger: document 2: not a readable PDF"; !strings.HasPrefix(err.Error(), want) {
				t.Errorf("err = %q, want it to start with %q", err, want)
			}
		})
	}
}

func TestMergingNothingIsAnError(t *testing.T) {
	ctx := newApp(t).Context()

	_, err := pdfmerger.From(ctx).Merge(ctx)

	if !errors.Is(err, pdfmerger.ErrNothingToMerge) {
		t.Errorf("err = %v, want ErrNothingToMerge", err)
	}
}

func TestACanceledMergeStops(t *testing.T) {
	ctx, cancel := context.WithCancel(newApp(t).Context())
	cancel()

	_, err := pdfmerger.From(ctx).Merge(ctx, pdfmerger.Bytes(pdf("A", 1), pdfmerger.All()))

	if !errors.Is(err, context.Canceled) || errors.Is(err, pdfmerger.ErrUnreadable) {
		t.Errorf("err = %v, want context.Canceled and not ErrUnreadable", err)
	}
}

func TestMergeReadsPathsAndSavesToAFile(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "in", "a.pdf")
	if err := os.MkdirAll(filepath.Dir(source), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, pdf("A", 2), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx := newApp(t).Context()

	merged, err := pdfmerger.From(ctx).Merge(ctx, pdfmerger.Path(source, pdfmerger.PageList(2)))
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "out", "case-files", "merged.pdf")
	if err := merged.Save(target); err != nil {
		t.Fatal(err)
	}

	saved, err := fs.ReadFile(os.DirFS(dir), "out/case-files/merged.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := pageTexts(t, saved), []string{"A p2"}; !slices.Equal(got, want) {
		t.Errorf("saved pages = %q, want %q", got, want)
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Errorf("saved file mode = %v, want -rw-------", got)
	}
}

func TestAMissingPathIsAnError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.pdf")
	ctx := newApp(t).Context()

	_, err := pdfmerger.From(ctx).Merge(ctx, pdfmerger.Path(path, pdfmerger.All()))

	if !errors.Is(err, os.ErrNotExist) || !strings.HasPrefix(err.Error(), "pdfmerger: "+path+": ") {
		t.Errorf("err = %v, want os.ErrNotExist naming %s", err, path)
	}
}

func TestTheDefaultMaxFileSizeIs32MiB(t *testing.T) {
	dir := t.TempDir()
	tests := []struct {
		size int
		want error
	}{
		{32 << 20, pdfmerger.ErrUnreadable},
		{32<<20 + 1, pdfmerger.ErrTooLarge},
	}
	for _, tt := range tests {
		path := filepath.Join(dir, "junk.pdf")
		if err := os.WriteFile(path, make([]byte, tt.size), 0o600); err != nil {
			t.Fatal(err)
		}
		ctx := newApp(t).Context()

		_, err := pdfmerger.From(ctx).Merge(ctx, pdfmerger.Path(path, pdfmerger.All()))

		if !errors.Is(err, tt.want) {
			t.Errorf("a file of %d bytes: err = %v, want %v", tt.size, err, tt.want)
		}
	}
}

func TestPathsAndDisksRefuseFilesOverTheMaxFileSize(t *testing.T) {
	fixture := pdf("A", 1)
	path := filepath.Join(t.TempDir(), "a.pdf")
	if err := os.WriteFile(path, fixture, 0o600); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name   string
		limit  int
		tooBig bool
	}{
		{"exactly the limit", len(fixture), false},
		{"one byte over", len(fixture) - 1, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := newAppWith(t, pdfmerger.New(func(cfg *pdfmerger.Config) {
				cfg.MaxFileSize = int64(tt.limit)
			}), laraveltest.FakeDisk("local"))
			ctx := client.Context()
			if err := client.Disk("local").Put(ctx, "a.pdf", fixture); err != nil {
				t.Fatal(err)
			}

			for _, document := range []pdfmerger.Document{
				pdfmerger.Path(path, pdfmerger.All()),
				pdfmerger.Disk(client.Disk("local").Disk, "a.pdf", pdfmerger.All()),
			} {
				_, err := pdfmerger.From(ctx).Merge(ctx, document)
				if got := errors.Is(err, pdfmerger.ErrTooLarge); got != tt.tooBig {
					t.Errorf("err = %v, want ErrTooLarge: %t", err, tt.tooBig)
				}
			}
		})
	}
}

func TestBytesAreNotLimitedByTheMaxFileSize(t *testing.T) {
	client := newApp(t, laraveltest.Env(map[string]string{"PDFMERGER_MAX_FILE_SIZE": "10"}))
	ctx := client.Context()

	if _, err := pdfmerger.From(ctx).Merge(ctx, pdfmerger.Bytes(pdf("A", 1), pdfmerger.All())); err != nil {
		t.Errorf("err = %v, want nil", err)
	}
}

func TestNewWorksOutsideAnApplication(t *testing.T) {
	ctx := context.Background()

	merged, err := pdfmerger.New().Merge(ctx, pdfmerger.Bytes(pdf("A", 2), pdfmerger.All()))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := pageTexts(t, merged.Bytes()), []string{"A p1", "A p2"}; !slices.Equal(got, want) {
		t.Errorf("pages = %q, want %q", got, want)
	}

	path := filepath.Join(t.TempDir(), "a.pdf")
	if err := os.WriteFile(path, pdf("A", 1), 0o600); err != nil {
		t.Fatal(err)
	}
	limited := pdfmerger.New(func(cfg *pdfmerger.Config) { cfg.MaxFileSize = 10 })
	if _, err := limited.Merge(ctx, pdfmerger.Path(path, pdfmerger.All())); !errors.Is(err, pdfmerger.ErrTooLarge) {
		t.Errorf("err = %v, want ErrTooLarge from a configure function", err)
	}
}

func TestMergingLeavesNoPdfcpuConfigurationOnDisk(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	configDir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	if _, err := pdfmerger.New().DuplexMerge(ctx,
		pdfmerger.Bytes(pdf("A", 1), pdfmerger.All()),
		pdfmerger.Bytes(pdf("B", 1), pdfmerger.All()),
	); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(configDir, "pdfcpu")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("pdfcpu config directory: err = %v, want it missing", err)
	}
}

func TestMergeRejectsSelectionsLargerThanTheDocument(t *testing.T) {
	ctx := newApp(t).Context()
	pages, err := pdfmerger.ParsePages("1-3,1-3,1")
	if err != nil {
		t.Fatal(err)
	}

	_, err = pdfmerger.From(ctx).Merge(ctx, pdfmerger.Bytes(pdf("A", 3), pages))

	if !errors.Is(err, pdfmerger.ErrInvalidPages) {
		t.Errorf("err = %v, want ErrInvalidPages", err)
	}
}

func TestMergeTakesASelectionAsLargeAsTheDocument(t *testing.T) {
	ctx := newApp(t).Context()

	merged, err := pdfmerger.From(ctx).Merge(ctx, pdfmerger.Bytes(pdf("A", 3), pdfmerger.PageList(2, 2, 2)))
	if err != nil {
		t.Fatal(err)
	}

	want := []string{"A p2", "A p2", "A p2"}
	if got := pageTexts(t, merged.Bytes()); !slices.Equal(got, want) {
		t.Errorf("pages = %q, want %q", got, want)
	}
}
