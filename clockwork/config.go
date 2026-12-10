package clockwork

import (
	"fmt"

	"go.laravel.com/config"
)

// Config is Clockwork's settings, read from CLOCKWORK_* environment
// variables and then changed by the functions passed to [New].
type Config struct {
	// Enable turns recording and the /__clockwork endpoints on.
	// CLOCKWORK_ENABLE sets it; unset, it follows APP_DEBUG.
	Enable bool
	// AllowProduction lets Clockwork run while APP_ENV is production. While
	// it is false, an enabled Clockwork stops the application from starting
	// there. CLOCKWORK_ALLOW_PRODUCTION sets it, false by default.
	AllowProduction bool
	// Authentication is a password the extension asks for before it shows
	// recorded requests. It may be empty only while APP_ENV is local or
	// testing, where the endpoints are then open to anyone who can reach the
	// application. CLOCKWORK_AUTHENTICATION sets it.
	Authentication string
	// StorageLimit is how many recorded requests are kept in memory. Past
	// it, the oldest is dropped. CLOCKWORK_STORAGE_LIMIT sets it, from 1 to
	// 10000, and it is 100 by default.
	StorageLimit int
	// MaxEntries is how many queries, and how many log entries, one request
	// keeps. CLOCKWORK_MAX_ENTRIES sets it, 500 by default.
	MaxEntries int
	// RedactHeaders names request headers stored as [redacted], besides the
	// built-in secret ones. CLOCKWORK_REDACT_HEADERS sets them,
	// comma-separated.
	RedactHeaders []string
	// Except lists path prefixes whose requests aren't recorded, such as
	// asset directories. CLOCKWORK_EXCEPT replaces the default list,
	// comma-separated.
	Except []string
}

// defaultExcept are the paths Laravel serves package assets and Vite builds
// from, and the files browsers ask for on their own.
var defaultExcept = []string{"/vendor/", "/build/", "/favicon.ico", "/robots.txt"}

func readConfig(env *config.Env, app config.App) Config {
	except := env.List("CLOCKWORK_EXCEPT")
	if len(except) == 0 {
		except = append([]string(nil), defaultExcept...)
	}

	return Config{
		Enable:          env.Bool("CLOCKWORK_ENABLE", app.Debug),
		AllowProduction: env.Bool("CLOCKWORK_ALLOW_PRODUCTION", false),
		Authentication:  env.String("CLOCKWORK_AUTHENTICATION", ""),
		StorageLimit:    env.Int("CLOCKWORK_STORAGE_LIMIT", 100),
		MaxEntries:      env.Int("CLOCKWORK_MAX_ENTRIES", 500),
		RedactHeaders:   env.List("CLOCKWORK_REDACT_HEADERS"),
		Except:          except,
	}
}

const maxStorageLimit = 10_000

func (cfg Config) check(environment config.Environment) error {
	switch {
	case environment == config.Production && !cfg.AllowProduction:
		return fmt.Errorf("clockwork is enabled while APP_ENV is production, where it would serve every request's headers, SQL and logs: set CLOCKWORK_ENABLE=false, or CLOCKWORK_ALLOW_PRODUCTION=true to run it anyway")
	case cfg.Authentication == "" && environment != config.Local && environment != config.Testing:
		return fmt.Errorf("clockwork is enabled without a password while APP_ENV is %s, where others may reach every request's headers, SQL and logs: set CLOCKWORK_AUTHENTICATION, or CLOCKWORK_ENABLE=false", environment)
	case cfg.StorageLimit < 1 || cfg.StorageLimit > maxStorageLimit:
		return fmt.Errorf("CLOCKWORK_STORAGE_LIMIT is %d: keep from 1 to %d requests", cfg.StorageLimit, maxStorageLimit)
	case cfg.MaxEntries < 1:
		return fmt.Errorf("CLOCKWORK_MAX_ENTRIES is %d: keep at least 1 entry", cfg.MaxEntries)
	}

	return nil
}
