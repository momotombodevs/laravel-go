package cssinliner_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/andybalholm/cascadia"
	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"golang.org/x/net/html"

	"github.com/momotombodevs/laravel-go/cssinliner"
)

func newApp(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	with = append([]laraveltest.Option{laraveltest.Env(map[string]string{
		"APP_URL":           "https://acme.test",
		"MAIL_MAILER":       "cssinliner",
		"CSSINLINER_MAILER": "outbox",
	})}, with...)

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{cssinliner.New()},
	}, with...)
}

type outbox struct {
	mu     sync.Mutex
	emails []*mail.Email
}

func (o *outbox) Install(_ testing.TB, options *laravel.Options) {
	options.Mailers = map[string]mail.Transport{"outbox": o}
}

func (o *outbox) Send(_ context.Context, email *mail.Email) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.emails = append(o.emails, email)

	return nil
}

func (o *outbox) only(t testing.TB) *mail.Email {
	t.Helper()
	o.mu.Lock()
	defer o.mu.Unlock()
	if len(o.emails) != 1 {
		t.Fatalf("the outbox mailer received %d emails, want 1", len(o.emails))
	}

	return o.emails[0]
}

func send(t testing.TB, client *laraveltest.Client, message mail.Message) {
	t.Helper()
	if err := mail.To(mail.Addr("taylor@example.com")).Send(client.Context(), message); err != nil {
		t.Fatal(err)
	}
}

func parse(t testing.TB, document string) *html.Node {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(document))
	if err != nil {
		t.Fatal(err)
	}

	return doc
}

func rawStyle(t testing.TB, document, selector string) string {
	t.Helper()
	n := cascadia.Query(parse(t, document), cascadia.MustCompile(selector))
	if n == nil {
		t.Fatalf("no element matches %s in:\n%s", selector, document)
	}
	for _, a := range n.Attr {
		if a.Key == "style" {
			return a.Val
		}
	}

	return ""
}

func styleOf(t testing.TB, document, selector string) map[string]string {
	t.Helper()
	style := map[string]string{}
	for declaration := range strings.SplitSeq(rawStyle(t, document, selector), ";") {
		if property, value, ok := strings.Cut(declaration, ":"); ok {
			style[strings.TrimSpace(property)] = strings.TrimSpace(value)
		}
	}

	return style
}

func styleElements(t testing.TB, document string) []string {
	t.Helper()
	var styles []string
	for _, n := range cascadia.QueryAll(parse(t, document), cascadia.MustCompile("style")) {
		styles = append(styles, n.FirstChild.Data)
	}

	return styles
}

func writeFile(t testing.TB, name, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
