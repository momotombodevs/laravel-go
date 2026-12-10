// Package html builds HTML elements and forms for Laravel Go views. Elements
// are immutable: each method returns a changed copy, and every attribute value
// and text is escaped when the element renders. A [Form] built for a request
// adds the CSRF token and the _method field, and its fields take their values
// from the old input of a failed submission, then from a bound model, then
// from a default, and get a class when their name has a validation error.
//
// It is a Go port of spatie/laravel-html.
package html

import (
	laravel "go.laravel.com"
)

// HTML is the package. Install it with laravel.Options.Packages.
type HTML struct {
	configure []func(cfg *Config)
	cfg       Config
}

// New returns the package. Each configure function changes the settings
// that the package read from the environment.
func New(configure ...func(cfg *Config)) *HTML {
	return &HTML{configure: configure}
}

// Register installs the package in an application: it reads the settings and
// adds the htmlForm view function.
func (h *HTML) Register(app *laravel.Registrar) error {
	cfg := Config{
		ErrorClass: app.Env().String("HTML_ERROR_CLASS", "is-invalid"),
	}
	for _, change := range h.configure {
		change(&cfg)
	}
	h.cfg = cfg

	app.Services(h)
	app.ViewFuncs(h.viewFuncs)

	return nil
}
