// Package pdfmerger merges PDF files, whole documents or selected pages, into
// one PDF in a Laravel Go application. Documents come from paths, bytes, or
// storage disks, and the merged PDF is saved to a file or a disk, downloaded,
// or shown in the browser.
//
// It is a Go port of webklex/laravel-pdfmerger, built on pdfcpu.
package pdfmerger

import (
	"context"

	laravel "go.laravel.com"
)

// Merger merges PDF documents with the application's settings. Install it
// with laravel.Options.Packages, and reach it from a handler, job, or command
// with From.
type Merger struct {
	configure []func(cfg *Config)
	cfg       Config
}

// New returns the package. Each configure function changes the settings that
// the package reads from the environment. Outside an application, the merger
// that New returns uses the default settings with those changes.
func New(configure ...func(cfg *Config)) *Merger {
	return &Merger{configure: configure, cfg: newConfig(nil, configure)}
}

// Register installs the package in an application: it reads the
// PDFMERGER_* settings and registers the Merger as a service.
func (m *Merger) Register(app *laravel.Registrar) error {
	cfg := newConfig(app.Env(), m.configure)
	if err := cfg.validate(); err != nil {
		return err
	}
	m.cfg = cfg
	app.Services(m)

	return nil
}

// From returns the Merger that ctx's application installed. It panics when
// the application does not list the package in laravel.Options.Packages.
func From(ctx context.Context) *Merger {
	return laravel.ServicesOf[*Merger](ctx)
}
