package cssinliner_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/momotombodevs/laravel-go/cssinliner"
)

func TestTheMoreSpecificRuleWins(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, css, paragraph, want string
	}{
		{"a class beats a type", `.note { color: blue } p { color: red }`, `<p class="note">`, "blue"},
		{"an ID beats a class", `#lead { color: green } .note { color: blue }`, `<p id="lead" class="note">`, "green"},
		{"two classes beat one", `.note.big { color: purple } .note { color: blue }`, `<p class="note big">`, "purple"},
		{"the later rule wins a tie", `.note { color: blue } .note { color: red }`, `<p class="note">`, "red"},
		{"the element's own style beats every rule", `#lead { color: green }`, `<p id="lead" style="color: black">`, "black"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			box := new(outbox)
			client := newApp(t, box)

			send(t, client, mail.Message{Subject: "Specificity", HTML: "<style>" + test.css + "</style>" + test.paragraph + "Hi</p>"})

			if got := styleOf(t, box.only(t).HTML, "p")["color"]; got != test.want {
				t.Errorf("p color = %q, want %q", got, test.want)
			}
		})
	}
}

func TestShorthandsAndLonghandsKeepTheirCascadeOrder(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, css, want string
	}{
		{"a more specific shorthand comes last", `p { margin-top: 8px } .note { margin: 0 }`, "margin-top: 8px; margin: 0"},
		{"a more specific longhand comes last", `.note { margin-top: 8px } p { margin: 0 }`, "margin: 0; margin-top: 8px"},
		{"an overridden shorthand moves after the longhands it beats", `p { margin: 0 } .note { margin-top: 8px } p.note { margin: 4px }`, "margin-top: 8px; margin: 4px"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			box := new(outbox)
			client := newApp(t, box)

			send(t, client, mail.Message{Subject: "Shorthand", HTML: "<style>" + test.css + `</style><p class="note">Hi</p>`})

			if got := rawStyle(t, box.only(t).HTML, "p"); got != test.want {
				t.Errorf("p style = %q, want %q", got, test.want)
			}
		})
	}
}

func TestImportantDeclarationsWin(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, css, paragraph, want string
	}{
		{"over a more specific rule", `#lead { color: green } p { color: red !important }`, `<p id="lead">`, "red"},
		{"over the element's own style", `p { color: red !important }`, `<p style="color: black">`, "red"},
		{"unless the element's own style is important too", `p { color: red !important }`, `<p style="color: black !important">`, "black !important"},
		{"over a later important rule only when more specific", `p.note { color: red !important } .note { color: blue !important }`, `<p class="note">`, "red"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			box := new(outbox)
			client := newApp(t, box)

			send(t, client, mail.Message{Subject: "Important", HTML: "<style>" + test.css + "</style>" + test.paragraph + "Hi</p>"})

			if got := styleOf(t, box.only(t).HTML, "p")["color"]; got != test.want {
				t.Errorf("p color = %q, want %q", got, test.want)
			}
		})
	}
}

func TestMediaQueriesAndPseudoClassesStayInAStyleElement(t *testing.T) {
	t.Parallel()
	box := new(outbox)
	client := newApp(t, box)
	css := `a { color: blue }
a:hover, a:focus { color: red }
p::first-line { font-weight: bold }
input:placeholder-shown { color: gray }
@media (max-width: 600px) { a { color: green !important } }`

	send(t, client, mail.Message{
		Subject: "Responsive",
		HTML:    `<html><head><style>` + css + `</style></head><body><p><a href="https://acme.test">Visit</a></p></body></html>`,
	})

	email := box.only(t)
	if got := styleOf(t, email.HTML, "a")["color"]; got != "blue" {
		t.Errorf("a color = %q, want blue", got)
	}
	if got := styleOf(t, email.HTML, "p"); len(got) != 0 {
		t.Errorf("p style = %v, want none: ::first-line can't be inlined", got)
	}
	styles := styleElements(t, email.HTML)
	if len(styles) != 1 {
		t.Fatalf("<style> elements = %q, want 1", styles)
	}
	if !strings.Contains(email.HTML, "</style></head>") {
		t.Errorf("HTML = %s, want the <style> element in the head", email.HTML)
	}
	for _, kept := range []string{"a:hover, a:focus { color: red }", "p::first-line { font-weight: bold }", "input:placeholder-shown { color: gray }", "@media (max-width: 600px) { a { color: green !important } }"} {
		if !strings.Contains(styles[0], kept) {
			t.Errorf("<style> = %q, want it to keep %q", styles[0], kept)
		}
	}
	if strings.Contains(styles[0], "a { color: blue }") {
		t.Errorf("<style> = %q, want the inlined rule gone from it", styles[0])
	}
}

func TestLaravelsMailLayoutIsInlined(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	writeFile(t, filepath.Join(base, "public", "css", "mail.css"), `.content p { color: #52525b }`)
	box := new(outbox)
	client := newApp(t, box, laraveltest.Env(map[string]string{"APP_BASE_PATH": base}), laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		options.Views = fstest.MapFS{"mails/welcome.html": {Data: []byte(`{{template "mail::layout" .}}
{{define "head"}}<link rel="stylesheet" href="{{url "/css/mail.css"}}">{{end}}
{{define "content"}}
<h1>Welcome to Acme</h1>
<p>Thanks for joining.</p>
{{template "mail::button" (dict "Label" "Get started" "URL" "https://acme.test/start")}}
{{end}}`)}}
	}))

	send(t, client, mail.Message{Subject: "Welcome", View: "mails.welcome"})

	email := box.only(t)
	if got := styleOf(t, email.HTML, "h1"); got["font-size"] != "24px" || got["color"] != "#09090b" {
		t.Errorf("h1 style = %v, want the layout's .content h1 rule inlined", got)
	}
	if got := styleOf(t, email.HTML, ".content p"); got["color"] != "#52525b" || got["margin"] != "0 0 16px" {
		t.Errorf("p style = %v, want the linked stylesheet's color and the layout's margin", got)
	}
	if got := styleOf(t, email.HTML, "a.button"); got["color"] != "#ffffff" || got["text-decoration"] != "none" {
		t.Errorf("button style = %v, want its own color and text-decoration to beat .content a", got)
	}
	styles := styleElements(t, email.HTML)
	if len(styles) != 1 || !strings.Contains(styles[0], "@media only screen and (max-width: 600px)") {
		t.Errorf("<style> elements = %q, want the layout's @media rule kept", styles)
	}
	if !strings.Contains(email.HTML, "<!--[if mso]>") {
		t.Errorf("HTML lost the layout's Outlook conditional comment:\n%s", email.HTML)
	}
}

func TestTheConfiguredCSSFilesApplyToEveryEmail(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	writeFile(t, filepath.Join(base, "resources", "css", "mail.css"), `p { color: gray; margin: 0 } .note { color: blue }`)
	box := new(outbox)
	client := newApp(t, box, laraveltest.Env(map[string]string{
		"APP_BASE_PATH":    base,
		"CSSINLINER_FILES": "resources/css/mail.css",
	}))

	send(t, client, mail.Message{Subject: "Own CSS", HTML: `<style>p { color: black }</style><p>Hi</p><p class="note">Note</p>`})
	send(t, client, mail.Message{Subject: "No CSS", HTML: `<p>Plain</p>`})

	own, plain := box.emails[0].HTML, box.emails[1].HTML
	if got := styleOf(t, own, "p"); got["color"] != "black" || got["margin"] != "0" {
		t.Errorf("p style = %v, want the email's own color and the file's margin", got)
	}
	if got := styleOf(t, own, "p.note")["color"]; got != "blue" {
		t.Errorf("p.note color = %q, want the file's more specific rule", got)
	}
	if got := styleOf(t, plain, "p")["color"]; got != "gray" {
		t.Errorf("p color = %q, want the file's rule in an email without CSS", got)
	}
}

func TestTheApplicationCanSetTheFilesInCode(t *testing.T) {
	t.Parallel()
	name := filepath.Join(t.TempDir(), "mail.css")
	writeFile(t, name, `p { color: teal }`)
	box := new(outbox)
	client := newApp(t, box, laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		options.Packages = []laravel.Package{cssinliner.New(func(cfg *cssinliner.Config) {
			cfg.Files = append(cfg.Files, name)
		})}
	}))

	send(t, client, mail.Message{Subject: "Configured", HTML: `<p>Hi</p>`})

	if got := styleOf(t, box.only(t).HTML, "p")["color"]; got != "teal" {
		t.Errorf("p color = %q, want teal", got)
	}
}

func TestAMissingCSSFileStopsTheApplication(t *testing.T) {
	t.Parallel()
	app, err := laravel.New(laravel.Options{
		Config:   laraveltest.Config(),
		Env:      config.NewEnv(map[string]string{"CSSINLINER_FILES": "resources/css/missing.css"}),
		Packages: []laravel.Package{cssinliner.New()},
	})
	if err == nil {
		_ = app.Close()
	}

	if err == nil || !strings.Contains(err.Error(), "CSSINLINER_FILES names resources/css/missing.css, which can't be read") {
		t.Errorf("got %v, want an error about CSSINLINER_FILES", err)
	}
}

func TestLinkedStylesheetsAreInlinedFromThePublicDirectory(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	writeFile(t, filepath.Join(base, "public", "css", "mail.css"), `h1 { color: navy } @media (max-width: 600px) { h1 { font-size: 20px !important } }`)
	writeFile(t, filepath.Join(base, "public", "css", "extra.css"), `p { color: gray }`)
	box := new(outbox)
	client := newApp(t, box, laraveltest.Env(map[string]string{"APP_BASE_PATH": base}))

	send(t, client, mail.Message{
		Subject: "Linked",
		HTML: `<html><head>
<link rel="stylesheet" href="https://acme.test/css/mail.css?id=3f2a">
<link rel="stylesheet" href="/css/extra.css">
</head><body><h1>Hi</h1><p>Text</p></body></html>`,
	})

	email := box.only(t)
	if got := styleOf(t, email.HTML, "h1")["color"]; got != "navy" {
		t.Errorf("h1 color = %q, want navy", got)
	}
	if got := styleOf(t, email.HTML, "p")["color"]; got != "gray" {
		t.Errorf("p color = %q, want gray", got)
	}
	if strings.Contains(email.HTML, "<link") {
		t.Errorf("HTML still links its stylesheets:\n%s", email.HTML)
	}
	if styles := styleElements(t, email.HTML); len(styles) != 1 || !strings.Contains(styles[0], "@media (max-width: 600px)") {
		t.Errorf("<style> elements = %q, want the linked @media rule kept", styles)
	}
}

func TestStylesheetsForOtherMediaAreLeftAlone(t *testing.T) {
	t.Parallel()
	box := new(outbox)
	client := newApp(t, box)

	send(t, client, mail.Message{
		Subject: "Print",
		HTML:    `<html><head><link rel="stylesheet" media="print" href="/print.css"><style media="print">p { color: red }</style><style media="screen">p { margin: 0 }</style></head><body><p>Hi</p></body></html>`,
	})

	email := box.only(t)
	if !strings.Contains(email.HTML, `<link rel="stylesheet" media="print" href="/print.css"/>`) {
		t.Errorf("HTML lost its print link:\n%s", email.HTML)
	}
	if got := styleOf(t, email.HTML, "p"); got["margin"] != "0" || got["color"] != "" {
		t.Errorf("p style = %v, want the screen rule inlined and the print rule left out", got)
	}
	if !strings.Contains(email.HTML, `<style media="print">p { color: red }</style>`) {
		t.Errorf("HTML lost its print stylesheet:\n%s", email.HTML)
	}
}

func TestLinkedStylesheetsAreLimitedTo1MiB(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	writeFile(t, filepath.Join(base, "public", "huge.css"), "p { color: red }"+strings.Repeat(" ", 1<<20))
	box := new(outbox)
	client := newApp(t, box, laraveltest.Env(map[string]string{"APP_BASE_PATH": base}))

	err := mail.To(mail.Addr("taylor@example.com")).Send(client.Context(), mail.Message{
		Subject: "Huge",
		HTML:    `<link rel="stylesheet" href="/huge.css"><p>Hi</p>`,
	})

	if err == nil || !strings.Contains(err.Error(), "is larger than 1048576 bytes") {
		t.Errorf("got %v, want an error about the stylesheet's size", err)
	}
}

func TestLinksToOtherSitesAreLeftAlone(t *testing.T) {
	t.Parallel()
	box := new(outbox)
	client := newApp(t, box)
	link := `<link rel="stylesheet" href="https://fonts.example.com/css2?family=Inter">`

	send(t, client, mail.Message{Subject: "Fonts", HTML: `<html><head>` + link + `<style>p { color: red }</style></head><body><p>Hi</p></body></html>`})

	email := box.only(t)
	if !strings.Contains(email.HTML, `<link rel="stylesheet" href="https://fonts.example.com/css2?family=Inter"`) {
		t.Errorf("HTML lost the link to another site:\n%s", email.HTML)
	}
	if got := styleOf(t, email.HTML, "p")["color"]; got != "red" {
		t.Errorf("p color = %q, want red", got)
	}
}

func TestLinksCantReadFilesOutsideThePublicDirectory(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	writeFile(t, filepath.Join(base, "secret.css"), `p { color: red }`)
	writeFile(t, filepath.Join(base, "public", "app.css"), ``)
	if err := os.Symlink(filepath.Join(base, "secret.css"), filepath.Join(base, "public", "escape.css")); err != nil {
		t.Fatal(err)
	}
	for _, href := range []string{"../secret.css", "/../../secret.css", "%2e%2e/secret.css", "https://acme.test/../secret.css", "escape.css"} {
		t.Run(href, func(t *testing.T) {
			t.Parallel()
			box := new(outbox)
			client := newApp(t, box, laraveltest.Env(map[string]string{"APP_BASE_PATH": base}))

			err := mail.To(mail.Addr("taylor@example.com")).Send(client.Context(), mail.Message{
				Subject: "Traversal",
				HTML:    `<link rel="stylesheet" href="` + href + `"><p>Hi</p>`,
			})

			if err == nil || !strings.Contains(err.Error(), "isn't a file in") {
				t.Errorf("got %v, want an error that the stylesheet isn't in the public directory", err)
			}
			if len(box.emails) != 0 {
				t.Errorf("the outbox received %d emails, want none", len(box.emails))
			}
		})
	}
}

func TestTheMailFakeCapturesEmailBeforeItIsInlined(t *testing.T) {
	t.Parallel()
	client := newApp(t)
	emails := mailtest.New(client)

	send(t, client, mail.Message{Subject: "Faked", HTML: `<style>p { color: red }</style><p>Hi</p>`})

	captured := emails.Emails()[0].HTML
	if styleOf(t, captured, "p")["color"] != "" {
		t.Errorf("captured HTML = %q, want it as rendered: the fake replaces the cssinliner mailer", captured)
	}
	inlined, err := cssinliner.Inline(client.Context(), captured)
	if err != nil {
		t.Fatal(err)
	}
	if got := styleOf(t, inlined, "p")["color"]; got != "red" {
		t.Errorf("p color = %q, want red", got)
	}
}

func TestInlineShowsAnEmailAsTheMailerSendsIt(t *testing.T) {
	t.Parallel()
	client := newApp(t, laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		options.Routes.Web = func(route *routing.Router, _ *config.Config) {
			route.Get("/mail-preview", func(r *web.Request) *web.Response {
				email, err := mail.Render(r, mail.Message{Subject: "Preview", HTML: `<style>h1 { color: navy }</style><h1>Preview</h1>`})
				if err != nil {
					return web.Fail(err)
				}
				inlined, err := cssinliner.Inline(r, email.HTML)
				if err != nil {
					return web.Fail(err)
				}

				return web.HTML(inlined)
			})
		}
	}))

	res := client.Get("/mail-preview").AssertOK()

	if got := styleOf(t, res.Body, "h1")["color"]; got != "navy" {
		t.Errorf("h1 color = %q, want navy", got)
	}
}
