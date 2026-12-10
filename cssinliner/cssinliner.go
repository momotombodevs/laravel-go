// Package cssinliner moves the CSS of the email a Laravel application sends
// into style attributes, because Gmail, Outlook, and other mail clients drop
// <style> elements.
//
// The package adds a mailer named cssinliner. Select it with
// MAIL_MAILER=cssinliner, and name the mailer that delivers the email with
// CSSINLINER_MAILER, such as resend.
package cssinliner

import (
	"context"
	"fmt"
	"net/url"

	laravel "go.laravel.com"
)

const mailerName = "cssinliner"

// Inliner inlines the CSS of outgoing email. Install it with
// laravel.Options.Packages.
type Inliner struct {
	configure []func(cfg *Config)

	enabled bool
	mailer  string
	files   stylesheet
	public  string
	site    *url.URL
}

// New returns the package. Each configure function changes the settings
// that the package read from the environment.
func New(configure ...func(cfg *Config)) *Inliner {
	return &Inliner{configure: configure}
}

// Register installs the package in an application: it reads the files in
// CSSINLINER_FILES, and adds the cssinliner mailer.
func (i *Inliner) Register(app *laravel.Registrar) error {
	cfg := configFrom(app.Env())
	for _, change := range i.configure {
		change(&cfg)
	}
	appConfig := app.Config()
	if err := cfg.checkMailer(appConfig.Mail); err != nil {
		return err
	}
	site, err := url.Parse(appConfig.App.URL)
	if err != nil {
		return fmt.Errorf("APP_URL is set to %q, which the stylesheet links of emails can't be resolved against: %w", appConfig.App.URL, err)
	}
	var files stylesheet
	if cfg.Enabled {
		if files, err = cfg.readFiles(appConfig.App.BasePath); err != nil {
			return err
		}
	}

	i.enabled, i.mailer, i.files = cfg.Enabled, cfg.Mailer, files
	i.public, i.site = appConfig.App.PublicPath(), site
	app.Services(i)
	app.Mailer(mailerName, mailer{inliner: i})

	return nil
}

// Inline returns html with its CSS moved into style attributes, as the
// cssinliner mailer sends it: the CSS of the files in CSSINLINER_FILES,
// then that of html's own <link rel="stylesheet"> and <style> elements. It
// returns html unchanged when CSSINLINER_ENABLED is off. Inline panics if
// ctx's application didn't install the package.
func Inline(ctx context.Context, html string) (string, error) {
	inlined, err := laravel.ServicesOf[*Inliner](ctx).inline(html)
	if err != nil {
		return "", fmt.Errorf("cssinliner: %w", err)
	}

	return inlined, nil
}
