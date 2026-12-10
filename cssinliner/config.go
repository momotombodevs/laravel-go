package cssinliner

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.laravel.com/config"
)

// Config is the package's settings.
type Config struct {
	// Enabled turns inlining on. CSSINLINER_ENABLED sets it, and it is on
	// unless set. When it is off, the cssinliner mailer passes each email on
	// as it was rendered.
	Enabled bool
	// Files are CSS files applied to every email, before the email's own CSS.
	// CSSINLINER_FILES sets them, separated by commas. A relative path is
	// relative to the application's base path.
	Files []string
	// Mailer names the mailer that delivers each email once its CSS is
	// inlined, such as resend. CSSINLINER_MAILER sets it.
	Mailer string
}

func configFrom(env *config.Env) Config {
	return Config{
		Enabled: env.Bool("CSSINLINER_ENABLED", true),
		Files:   env.List("CSSINLINER_FILES"),
		Mailer:  env.String("CSSINLINER_MAILER", ""),
	}
}

func (c Config) checkMailer(mail config.Mail) error {
	switch {
	case c.Mailer == mailerName:
		return fmt.Errorf("CSSINLINER_MAILER is set to %s, which would send each email back to itself: name the mailer that delivers the email, such as resend", mailerName)
	case c.Mailer == "failover" && slices.Contains(mail.Failover, mailerName):
		return fmt.Errorf("CSSINLINER_MAILER is set to failover, which tries the %s mailer and would send each email back to it: remove %s from the failover mailers, or name another mailer", mailerName, mailerName)
	case c.Mailer == "" && (mail.Mailer == mailerName || slices.Contains(mail.Failover, mailerName)):
		return fmt.Errorf("MAIL_MAILER sends email through the %s mailer, so set CSSINLINER_MAILER to the mailer that delivers it, such as resend", mailerName)
	}

	return nil
}

func (c Config) readFiles(basePath string) (stylesheet, error) {
	css := make([]string, len(c.Files))
	for i, name := range c.Files {
		if !filepath.IsAbs(name) {
			name = filepath.Join(basePath, name)
		}
		data, err := os.ReadFile(filepath.Clean(name))
		if err != nil {
			return stylesheet{}, fmt.Errorf("CSSINLINER_FILES names %s, which can't be read: %w", c.Files[i], err)
		}
		css[i] = string(data)
	}

	return parseStylesheet(strings.Join(css, "\n")), nil
}
