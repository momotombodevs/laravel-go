package pdfmerger_test

import (
	"net/url"
	"slices"
	"testing"

	"go.laravel.com/laraveltest"

	"github.com/momotombodevs/laravel-go/pdfmerger"
)

func TestDownloadMakesTheBrowserSaveTheMergedPDF(t *testing.T) {
	res := newApp(t).Get("/case-file").
		AssertOK().
		AssertHeader("Content-Type", "application/pdf").
		AssertDownload("merged.pdf")

	if got, want := pageTexts(t, []byte(res.Body)), []string{"Invoice p1", "Annex p1"}; !slices.Equal(got, want) {
		t.Errorf("downloaded pages = %q, want %q", got, want)
	}
}

func TestDownloadNames(t *testing.T) {
	tests := []struct {
		name   string
		client func(t *testing.T) *laraveltest.Client
		query  string
		want   string
	}{
		{"given", func(t *testing.T) *laraveltest.Client { return newApp(t) }, "case-7.pdf", "case-7.pdf"},
		{"from the environment", func(t *testing.T) *laraveltest.Client {
			return newApp(t, laraveltest.Env(map[string]string{"PDFMERGER_FILE_NAME": "expediente.pdf"}))
		}, "", "expediente.pdf"},
		{"from a configure function", func(t *testing.T) *laraveltest.Client {
			return newAppWith(t, pdfmerger.New(func(cfg *pdfmerger.Config) { cfg.FileName = "bundle.pdf" }))
		}, "", "bundle.pdf"},
		{"from a configure function over the environment", func(t *testing.T) *laraveltest.Client {
			return newAppWith(t,
				pdfmerger.New(func(cfg *pdfmerger.Config) { cfg.FileName = "bundle.pdf" }),
				laraveltest.Env(map[string]string{"PDFMERGER_FILE_NAME": "expediente.pdf"}),
			)
		}, "", "bundle.pdf"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.client(t).Get("/case-file?name=" + url.QueryEscape(tt.query)).
				AssertOK().
				AssertDownload(tt.want)
		})
	}
}

func TestInlineShowsTheMergedPDFInTheBrowser(t *testing.T) {
	tests := []struct {
		name string
		want string
	}{
		{"", `inline; filename="merged.pdf"`},
		{"Expediente 7.pdf", `inline; filename="Expediente 7.pdf"`},
		{"Año 7.pdf", `inline; filename="A_o 7.pdf"; filename*=UTF-8''A%C3%B1o%207.pdf`},
		{"a\"b\r\nc.pdf", `inline; filename="a_b__c.pdf"; filename*=UTF-8''a%22b%0D%0Ac.pdf`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			newApp(t).Get("/case-file/preview?pages=all&name="+url.QueryEscape(tt.name)).
				AssertOK().
				AssertHeader("Content-Type", "application/pdf").
				AssertHeader("Content-Disposition", tt.want)
		})
	}
}

func TestAPageSelectionFromARequest(t *testing.T) {
	client := newApp(t)

	res := client.Get("/case-file/preview?pages=" + url.QueryEscape("2-3, 5")).AssertOK()
	if got, want := pageTexts(t, []byte(res.Body)), []string{"Contract p2", "Contract p3", "Contract p5"}; !slices.Equal(got, want) {
		t.Errorf("pages = %q, want %q", got, want)
	}

	client.WithHeader("Accept", "application/json").
		Get("/case-file/preview?pages=" + url.QueryEscape("5-2")).
		AssertInvalid("pages")
}
