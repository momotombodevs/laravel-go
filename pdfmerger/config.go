package pdfmerger

import (
	"errors"
	"fmt"

	"go.laravel.com/config"
)

const (
	defaultFileName    = "merged.pdf"
	defaultMaxFileSize = 32 << 20
)

// Config is the package's settings.
type Config struct {
	// FileName names a merged PDF that is downloaded or shown in the browser
	// without a name of its own. PDFMERGER_FILE_NAME sets it, and it is
	// merged.pdf unless set.
	FileName string

	// MaxFileSize is the largest PDF, in bytes, that Path and Disk read.
	// PDFMERGER_MAX_FILE_SIZE sets it, and it is 33554432 (32 MiB) unless set.
	MaxFileSize int64
}

func newConfig(env *config.Env, configure []func(cfg *Config)) Config {
	cfg := Config{FileName: defaultFileName, MaxFileSize: defaultMaxFileSize}
	if env != nil {
		cfg.FileName = env.String("PDFMERGER_FILE_NAME", cfg.FileName)
		cfg.MaxFileSize = int64(env.Int("PDFMERGER_MAX_FILE_SIZE", defaultMaxFileSize))
	}
	for _, change := range configure {
		change(&cfg)
	}

	return cfg
}

func (cfg Config) validate() error {
	if cfg.FileName == "" {
		return errors.New("pdfmerger: the file name is empty: set PDFMERGER_FILE_NAME, or leave it unset for merged.pdf")
	}
	if cfg.MaxFileSize < 1 {
		return fmt.Errorf("pdfmerger: PDFMERGER_MAX_FILE_SIZE is %d: set it to the largest PDF to read, in bytes", cfg.MaxFileSize)
	}

	return nil
}
