package chunkupload

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"go.laravel.com/config"
)

// Config is the package's settings.
type Config struct {
	// Disk names the storage disk that keeps chunks and assembled files,
	// under chunkupload/. CHUNKUPLOAD_DISK sets it, and it is local unless
	// set.
	Disk string
	// MaxSize is the largest file, in bytes, that chunks may add up to.
	// CHUNKUPLOAD_MAX_SIZE sets it, and it is 1 GiB unless set.
	MaxSize int64
	// ClearAfter is how long an upload may go without a new chunk before
	// chunkupload:clear deletes it. CHUNKUPLOAD_CLEAR_AFTER sets it as a Go
	// duration, like 24h, and it is 24 hours unless set.
	ClearAfter time.Duration
	// Schedule runs chunkupload:clear every hour when the application runs
	// its scheduler. CHUNKUPLOAD_SCHEDULE sets it, and it is on unless set.
	Schedule bool
}

func readConfig(env *config.Env, app *config.Config, configure []func(cfg *Config)) (Config, error) {
	cfg := Config{
		Disk:       env.String("CHUNKUPLOAD_DISK", "local"),
		MaxSize:    env.Value("CHUNKUPLOAD_MAX_SIZE", int64(1<<30), parseSize),
		ClearAfter: env.Value("CHUNKUPLOAD_CLEAR_AFTER", 24*time.Hour, parseDuration),
		Schedule:   env.Bool("CHUNKUPLOAD_SCHEDULE", true),
	}
	for _, change := range configure {
		change(&cfg)
	}

	if _, ok := app.Filesystems.Disks[cfg.Disk]; !ok {
		return cfg, fmt.Errorf("chunkupload: there is no %q disk: set CHUNKUPLOAD_DISK to a disk in config.Filesystems.Disks", cfg.Disk)
	}
	if cfg.MaxSize <= 0 {
		return cfg, errors.New("chunkupload: the maximum size must be above zero: check CHUNKUPLOAD_MAX_SIZE")
	}
	if cfg.ClearAfter <= 0 {
		return cfg, errors.New("chunkupload: the clear time must be above zero: check CHUNKUPLOAD_CLEAR_AFTER")
	}

	return cfg, nil
}

func parseSize(value string) (int64, error) {
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil || n <= 0 {
		return 0, errors.New("isn't a whole number of bytes above zero")
	}

	return n, nil
}

func parseDuration(value string) (time.Duration, error) {
	d, err := time.ParseDuration(value)
	if err != nil || d <= 0 {
		return 0, errors.New("isn't a duration above zero, like 24h")
	}

	return d, nil
}
