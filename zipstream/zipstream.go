// Package zipstream builds zip archives on the fly and streams them to the
// browser as a download, without a temporary file and without holding the
// archive in memory. Files come from local paths, storage disks, and raw
// content, and the same zip can be saved to a disk instead.
package zipstream

import (
	"context"

	laravel "go.laravel.com"
)

// Zipper creates zips with the settings the application chose. Install it
// with laravel.Options.Packages, and reach it from a handler with [From].
type Zipper struct {
	configure []func(cfg *Config)
	cfg       Config
}

// New returns the package. Each configure function changes the settings that
// the package read from the environment.
func New(configure ...func(cfg *Config)) *Zipper {
	return &Zipper{configure: configure}
}

// Register reads the package's settings and registers the Zipper as a
// service. It returns an error for a setting that can't work.
func (z *Zipper) Register(app *laravel.Registrar) error {
	cfg := readConfig(app.Env())
	for _, change := range z.configure {
		change(&cfg)
	}
	if err := cfg.validate(); err != nil {
		return err
	}
	z.cfg = cfg
	app.Services(z)

	return nil
}

// From returns the Zipper that ctx's application installed. It panics when
// the application doesn't list the package in laravel.Options.Packages.
func From(ctx context.Context) *Zipper {
	return laravel.ServicesOf[*Zipper](ctx)
}

// Create starts an empty zip that the browser saves as name.
func (z *Zipper) Create(name string) *Zip {
	return &Zip{name: name, cfg: z.cfg}
}
