package zipstream

import (
	"archive/zip"
	"errors"
	"fmt"
	"strings"

	"go.laravel.com/config"
)

// Config is the package's settings.
type Config struct {
	// Method compresses each file: zip.Store, the default, copies files as
	// they are, which is fast, light on the CPU, and lets a download announce
	// its size. zip.Deflate makes the zip smaller.
	// ZIPSTREAM_COMPRESSION_METHOD sets it to store or deflate.
	Method uint16
	// PredictSize sends a Content-Length header with a zip whose Method is
	// zip.Store and whose size is under 4 GiB, so browsers show the download's
	// progress. ZIPSTREAM_PREDICT_SIZE sets it, and it is on unless set.
	PredictSize bool
	// Conflict decides what happens to a file whose path in the zip another
	// file already has. ZIPSTREAM_CONFLICT_STRATEGY sets it to skip, the
	// default, replace, or rename.
	Conflict Conflict
	// CaseInsensitiveConflicts treats paths that differ only in case, like
	// FILE.txt and file.TXT, as the same path, as Windows and macOS do when
	// they extract the zip. ZIPSTREAM_CASE_INSENSITIVE_CONFLICTS sets it, and
	// it is on unless set.
	CaseInsensitiveConflicts bool
}

// Conflict is what a zip does with a file whose path in the zip another file
// already has.
type Conflict int

const (
	// Skip keeps the first file and leaves the later ones out.
	Skip Conflict = iota
	// Replace keeps the last file, in the place of the first.
	Replace
	// Rename adds a number to the later file's name, so a second file.txt
	// becomes file_1.txt.
	Rename
)

var (
	methods   = map[string]uint16{"store": zip.Store, "deflate": zip.Deflate}
	conflicts = map[string]Conflict{"skip": Skip, "replace": Replace, "rename": Rename}
)

func readConfig(env *config.Env) Config {
	return Config{
		Method:                   env.Value("ZIPSTREAM_COMPRESSION_METHOD", zip.Store, parseMethod),
		PredictSize:              env.Bool("ZIPSTREAM_PREDICT_SIZE", true),
		Conflict:                 env.Value("ZIPSTREAM_CONFLICT_STRATEGY", Skip, parseConflict),
		CaseInsensitiveConflicts: env.Bool("ZIPSTREAM_CASE_INSENSITIVE_CONFLICTS", true),
	}
}

func parseMethod(value string) (uint16, error) {
	if method, ok := methods[strings.ToLower(value)]; ok {
		return method, nil
	}

	return 0, errors.New("isn't store or deflate")
}

func parseConflict(value string) (Conflict, error) {
	if conflict, ok := conflicts[strings.ToLower(value)]; ok {
		return conflict, nil
	}

	return 0, errors.New("isn't skip, replace, or rename")
}

func (cfg Config) validate() error {
	if cfg.Method != zip.Store && cfg.Method != zip.Deflate {
		return fmt.Errorf("zipstream: Config.Method is %d: set it to zip.Store or zip.Deflate, or set ZIPSTREAM_COMPRESSION_METHOD to store or deflate", cfg.Method)
	}
	if cfg.Conflict < Skip || cfg.Conflict > Rename {
		return fmt.Errorf("zipstream: Config.Conflict is %d: set it to zipstream.Skip, Replace, or Rename, or set ZIPSTREAM_CONFLICT_STRATEGY to skip, replace, or rename", cfg.Conflict)
	}

	return nil
}
