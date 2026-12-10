# CSS Inliner

Inlines the CSS of the email your Laravel Go application sends. Gmail, Outlook, and other mail clients ignore `<style>` elements and linked stylesheets, so the package moves each rule into the `style` attribute of the elements it selects, in the order a browser applies them. Rules that can't be inlined, like `@media` queries and `:hover`, stay in a `<style>` element for the clients that read one.

A Go port of [`fedeisas/laravel-mail-css-inliner`](https://github.com/fedeisas/laravel-mail-css-inliner). Community package, not affiliated with Laravel.

## Installation

Add the module to your application:

```shell
go get github.com/momotombodevs/laravel-go/cssinliner
```

Then add the package to `Packages` in `bootstrap/app.go`:

```go
package bootstrap

import (
	"github.com/momotombodevs/laravel-go/cssinliner"
	laravel "go.laravel.com"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{cssinliner.New()},
		// ...
	}
}
```

The package adds a mailer named `cssinliner`, which inlines each email's CSS and then hands the email to the mailer that delivers it. Make it your default mailer, and name the mailer that delivers in `CSSINLINER_MAILER`:

```ini
MAIL_MAILER=cssinliner
CSSINLINER_MAILER=resend
```

Your mail code doesn't change. Every email that goes through the default mailer is inlined: the email you `Send`, the email you `Queue` (inlined when the worker sends it), and the email of your [notifications](https://laravel.com/go/docs/notifications). Laravel Go doesn't let a package wrap the application's other mailers, so an email you send through a mailer by name, like `mail.Use("ses")`, isn't inlined.

## Configuration

| Variable | Sets | Default |
| --- | --- | --- |
| `CSSINLINER_MAILER` | The mailer that delivers each email once its CSS is inlined, such as `resend`, `ses`, `failover`, or `log`. The application doesn't start when `MAIL_MAILER` is `cssinliner` and this is unset. | None |
| `CSSINLINER_FILES` | CSS files applied to every email, separated by commas. A relative path starts at the application's base path. The application doesn't start when a file can't be read. | None |
| `CSSINLINER_ENABLED` | Whether the mailer inlines CSS. When it's `false`, the mailer passes each email on as it was rendered, and doesn't read `CSSINLINER_FILES`. | `true` |

To set the files in code instead, pass a function to `New`:

```go
Packages: []laravel.Package{
	cssinliner.New(func(cfg *cssinliner.Config) {
		cfg.Files = append(cfg.Files, "resources/css/mail.css")
	}),
},
```

## Usage

Style your email as you would a web page, with a `<style>` element or a stylesheet in your `public` directory. For example, a base view that every email renders:

```html
<!-- resources/views/mails/base.html -->

{{template "mail::layout" .}}

{{define "head"}}
<link rel="stylesheet" href="{{url "/css/mail.css"}}">
<style>
.content h1 { color: #4f46e5; }
.content a:hover { color: #4338ca; }
@media only screen and (max-width: 600px) {
    .content h1 { font-size: 20px !important; }
}
</style>
{{end}}
```

The inliner applies the CSS this way:

- The files in `CSSINLINER_FILES` come first, then each `<link rel="stylesheet">` and `<style>` element in the order they appear. As in a browser, the more specific selector wins, the later rule wins a tie, an element's own `style` attribute beats every rule, and an `!important` declaration beats those without one.
- A rule's `!important` isn't copied into the `style` attribute, so the `!important` overrides in your `@media` rules still apply on small screens.
- At-rules such as `@media`, rules for `:hover`, `:focus`, `:active`, `:visited`, and `:target`, pseudo-elements like `::first-line`, and selectors the inliner can't parse stay in one `<style>` element in the `<head>`. The rules that were inlined are removed.
- `<style>` and `<link>` elements for other media, like `media="print"`, are left as they are.
- The plain-text body isn't changed. An email without HTML, or without any CSS, is passed on as it was rendered.

### Linked stylesheets

When a `<link rel="stylesheet">` points at a path, or at a URL on your `APP_URL` (like the one `{{url "/css/mail.css"}}` builds), the inliner reads the file from your `public` directory, ignoring any query string, and removes the link. A link to another site, like a web font, stays in the email and is never fetched.

A link to a file outside `public` (through `../` or a symbolic link), to a file that doesn't exist, or to a file larger than 1 MiB fails the send with an error, so an email doesn't go out without its styles.

### Previewing an email

To preview an email in your browser as the mailer sends it, pass its HTML to `cssinliner.Inline` in a route that you register only in the local environment:

```go
// handlers/mailpreview/mailpreview.go
package mailpreview

import (
	"github.com/momotombodevs/laravel-go/cssinliner"
	"go.laravel.com/mail"
	"go.laravel.com/web"

	"app/mails"
)

func Welcome(r *web.Request) *web.Response {
	email, err := mail.Render(r, mails.Welcome{})
	if err != nil {
		return web.Fail(err)
	}

	html, err := cssinliner.Inline(r, email.HTML)
	if err != nil {
		return web.Fail(err)
	}

	return web.HTML(html)
}
```

### Testing

`mailtest.New` replaces every mailer, `cssinliner` included, so the email your tests capture is the email as it was rendered. To check the inlined HTML, pass the captured HTML to `cssinliner.Inline`:

```go
emails := mailtest.New(client)

// Send the email...

html, err := cssinliner.Inline(client.Context(), emails.Emails()[0].HTML)
```

## Differences from the PHP package

- The PHP package changes every message through a Symfony Mailer event. Laravel Go has no such event and doesn't let a package wrap another mailer, so this package is a mailer you select with `MAIL_MAILER`, in front of the one `CSSINLINER_MAILER` names. Email sent through another mailer by name isn't inlined.
- The PHP package reads each linked stylesheet with `file_get_contents`, from any path or URL. This package reads only files in `public`, and never fetches another site.
- The PHP package keeps the original `<style>` elements. This package removes the rules it inlined and keeps only those it can't inline.
- `CSSINLINER_ENABLED` and `CSSINLINER_MAILER` are new. `CSSINLINER_FILES` is the PHP package's `css-files`.
- Selectors are matched by [cascadia](https://github.com/andybalholm/cascadia) instead of CssToInlineStyles. A rule whose selector cascadia can't parse stays in the `<style>` element.
- The CSS rules and declarations are split by this package, not by a CSS library. The Go inliner [go-premailer](https://github.com/vanng822/go-premailer) depends on [vanng822/css](https://github.com/vanng822/css), which has had no release since 2021, and no widely used, maintained Go CSS parser was left to build on.
