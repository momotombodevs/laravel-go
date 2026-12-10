// Package clockwork records what each request of a Laravel Go application
// did (its status, duration, headers, database queries and log entries) and
// serves it to the Clockwork browser extension for Chrome and Firefox.
//
// It is a development tool: it stays off unless APP_DEBUG or
// CLOCKWORK_ENABLE is true, and an enabled Clockwork stops the application
// from starting in production unless CLOCKWORK_ALLOW_PRODUCTION is true.
package clockwork

import (
	"log/slog"

	laravel "go.laravel.com"
)

// Clockwork records requests and serves them to the Clockwork browser
// extension. Install it with laravel.Options.Packages.
type Clockwork struct {
	configure []func(cfg *Config)
}

// New returns the package. Each configure function changes the settings
// that the package read from the environment.
func New(configure ...func(cfg *Config)) *Clockwork {
	return &Clockwork{configure: configure}
}

// Register installs Clockwork in an application. While Clockwork is off it
// adds nothing, so /__clockwork answers 404 and responses carry no Clockwork
// headers. It returns an error when Clockwork is on in production without
// CLOCKWORK_ALLOW_PRODUCTION, or when a limit is below 1.
func (c *Clockwork) Register(app *laravel.Registrar) error {
	settings := app.Config()
	cfg := readConfig(app.Env(), settings.App)
	for _, change := range c.configure {
		change(&cfg)
	}
	if !cfg.Enable {
		return nil
	}
	if err := cfg.check(settings.App.Env); err != nil {
		return err
	}

	rec := newRecorder(cfg)
	api := endpoints{storage: rec.storage, key: settings.App.Key}
	if cfg.Authentication != "" {
		api.token = authenticationToken(api.key, cfg.Authentication)
	}

	app.Middleware(func(m *laravel.Middleware) {
		m.Global.Prepend(rec)
	})
	app.LogHandler(func(next slog.Handler) slog.Handler {
		return slog.NewMultiHandler(next, logRecorder{})
	})
	app.Bare(api.routes)

	return nil
}
