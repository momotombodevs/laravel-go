// Package chunkupload receives files that browsers upload in chunks, from
// Resumable.js, Flow.js, simple-uploader.js, Dropzone, and any client that
// sends each chunk with a Content-Range header, and hands the handler the
// whole file once its last chunk arrives.
package chunkupload

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/schedule"
)

// ChunkUpload receives chunked uploads. Install it with
// laravel.Options.Packages.
type ChunkUpload struct {
	configure []func(cfg *Config)
	cfg       Config
}

// New returns the package. Each configure function changes the settings
// that the package read from the environment.
func New(configure ...func(cfg *Config)) *ChunkUpload {
	return &ChunkUpload{configure: configure}
}

// Register installs the package in an application: its service, the
// chunkupload:clear command, and an hourly schedule for that command.
func (c *ChunkUpload) Register(app *laravel.Registrar) error {
	cfg, err := readConfig(app.Env(), app.Config(), c.configure)
	if err != nil {
		return err
	}
	c.cfg = cfg

	app.Services(c)
	app.Commands(&clearCommand{})
	if cfg.Schedule {
		app.Schedule(func(_ context.Context, s *schedule.Schedule) {
			s.Command("chunkupload:clear").Hourly()
		})
	}

	return nil
}

// From returns the ChunkUpload that ctx's application installed. It panics
// when the application didn't list the package in laravel.Options.Packages.
func From(ctx context.Context) *ChunkUpload {
	return laravel.ServicesOf[*ChunkUpload](ctx)
}
