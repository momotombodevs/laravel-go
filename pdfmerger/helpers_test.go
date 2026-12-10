package pdfmerger_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"regexp"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/momotombodevs/laravel-go/pdfmerger"
)

func newApp(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	return newAppWith(t, pdfmerger.New(), with...)
}

func newAppWith(t testing.TB, merger *pdfmerger.Merger, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{merger},
		Routes:   laravel.Routes{Web: routes},
	}, with...)
}

func routes(route *routing.Router, _ *config.Config) {
	route.Get("/case-file", func(r *web.Request) *web.Response {
		merged, err := pdfmerger.From(r).Merge(r,
			pdfmerger.Bytes(pdf("Invoice", 1), pdfmerger.All()),
			pdfmerger.Bytes(pdf("Annex", 1), pdfmerger.All()),
		)
		if err != nil {
			return web.Fail(err)
		}

		return merged.Download(r.URL.Query().Get("name"))
	})

	route.Get("/case-file/preview", func(r *web.Request) *web.Response {
		pages, err := pdfmerger.ParsePages(r.URL.Query().Get("pages"))
		if err != nil {
			return web.Invalid("pages", "Use all, a list such as 1, 3, or a range such as 2-5.")
		}

		merged, err := pdfmerger.From(r).Merge(r, pdfmerger.Bytes(pdf("Contract", 5), pages))
		if err != nil {
			return web.Fail(err)
		}

		return merged.Inline(r.URL.Query().Get("name"))
	})
}

// Letter size, unlike pdfcpu's A4 default, and a size and font inherited from
// the page tree let the tests see that both survive a merge.
func pdf(label string, pages int) []byte {
	var out bytes.Buffer
	var offsets []int
	object := func(body string) {
		offsets = append(offsets, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", len(offsets), body)
	}

	kids := make([]string, pages)
	for i := range kids {
		kids[i] = fmt.Sprintf("%d 0 R", 4+2*i)
	}

	out.WriteString("%PDF-1.4\n")
	object("<< /Type /Catalog /Pages 2 0 R >>")
	object(fmt.Sprintf(
		"<< /Type /Pages /Kids [%s] /Count %d /MediaBox [0 0 612 792] /Resources << /Font << /F1 3 0 R >> >> >>",
		strings.Join(kids, " "), pages,
	))
	object("<< /Type /Font /Subtype /Type1 /BaseFont /Courier >>")
	for i := range pages {
		object(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /Contents %d 0 R >>", 5+2*i))
		content := fmt.Sprintf("BT /F1 24 Tf 72 720 Td (%s p%d) Tj ET", label, i+1)
		object(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content))
	}

	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, xref)

	return out.Bytes()
}

var shownText = regexp.MustCompile(`\((.*?)\)\s*Tj`)

func pageTexts(t testing.TB, content []byte) []string {
	t.Helper()

	ctx := context.Background()
	document, err := api.ReadAndValidate(ctx, bytes.NewReader(content), model.NewStatelessConfiguration())
	if err != nil {
		t.Fatalf("read merged PDF: %v", err)
	}

	texts := make([]string, document.PageCount)
	for i := range texts {
		stream, err := pdfcpu.ExtractPageContent(ctx, document, i+1)
		if err != nil {
			t.Fatalf("read page %d: %v", i+1, err)
		}
		operators, err := io.ReadAll(stream)
		if err != nil {
			t.Fatalf("read page %d: %v", i+1, err)
		}
		if match := shownText.FindSubmatch(operators); match != nil {
			texts[i] = string(match[1])
		}
	}

	return texts
}

func pageFonts(t testing.TB, content []byte) []string {
	t.Helper()

	ctx := context.Background()
	document, err := api.ReadAndValidate(ctx, bytes.NewReader(content), model.NewStatelessConfiguration())
	if err != nil {
		t.Fatalf("read merged PDF: %v", err)
	}

	fonts := make([]string, document.PageCount)
	for i := range fonts {
		_, _, attrs, err := document.PageDict(ctx, i+1, false)
		if err != nil {
			t.Fatalf("read page %d: %v", i+1, err)
		}
		used, err := document.DereferenceDict(attrs.Resources["Font"])
		if err != nil {
			t.Fatalf("read the fonts of page %d: %v", i+1, err)
		}
		var names []string
		for _, font := range used {
			dict, err := document.DereferenceDict(font)
			if err != nil {
				t.Fatalf("read a font of page %d: %v", i+1, err)
			}
			if name := dict.NameEntry("BaseFont"); name != nil {
				names = append(names, *name)
			}
		}
		fonts[i] = strings.Join(names, ",")
	}

	return fonts
}

func pageSizes(t testing.TB, content []byte) []types.Dim {
	t.Helper()

	sizes, err := api.PageDims(context.Background(), bytes.NewReader(content), model.NewStatelessConfiguration())
	if err != nil {
		t.Fatalf("read page sizes: %v", err)
	}

	return sizes
}

func encrypted(t testing.TB, content []byte) []byte {
	t.Helper()

	conf := model.NewStatelessConfiguration()
	conf.Cmd = model.ENCRYPT
	conf.UserPW = "secret"
	conf.OwnerPW = "owner-secret"
	conf.EncryptUsingAES = true
	conf.EncryptKeyLength = 256

	var out bytes.Buffer
	if err := api.Encrypt(context.Background(), bytes.NewReader(content), &out, conf); err != nil {
		t.Fatalf("encrypt fixture: %v", err)
	}

	return out.Bytes()
}
