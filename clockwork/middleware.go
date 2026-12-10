package clockwork

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/web"
)

const (
	apiPath  = "/__clockwork"
	redacted = "[redacted]"
)

var (
	secretHeaders     = []string{"authorization", "proxy-authorization", "cookie", "set-cookie", "x-csrf-token", "x-xsrf-token"}
	secretHeaderWords = []string{"auth", "token", "secret", "password", "key", "session", "csrf", "xsrf", "signature"}
)

type recorder struct {
	storage       *storage
	maxEntries    int
	redactHeaders []string
	except        []string
}

func newRecorder(cfg Config) *recorder {
	redact := make([]string, len(cfg.RedactHeaders))
	for i, name := range cfg.RedactHeaders {
		redact[i] = strings.ToLower(name)
	}

	return &recorder{
		storage:       newStorage(cfg.StorageLimit),
		maxEntries:    cfg.MaxEntries,
		redactHeaders: redact,
		except:        cfg.Except,
	}
}

func (rec *recorder) Handle(r *web.Request, next web.Next) *web.Response {
	if !rec.records(r) {
		return next(r)
	}

	started := date.Now(r)
	id := newID(started)
	c := newCollector(started, rec.maxEntries)

	res := next(r.WithContext(c.context(r.Context())))

	duration, queries, log := c.finish()
	body, err := json.Marshal(newMetadata(recording{
		id:       id,
		started:  started,
		duration: duration,
		method:   r.Method,
		url:      r.Root() + r.URL.Path,
		uri:      r.URL.Path,
		headers:  rec.headers(r),
		status:   cmp.Or(res.Status, http.StatusOK),
		queries:  queries,
		log:      log,
	}))
	if err != nil {
		r.Report(fmt.Errorf("clockwork: encoding the request %s: %w", id, err))

		return res
	}
	rec.storage.add(id, body)

	return res.
		WithHeader("X-Clockwork-Id", id).
		WithHeader("X-Clockwork-Version", protocolVersion).
		WithHeader("X-Clockwork-Path", apiPath+"/")
}

func (rec *recorder) records(r *web.Request) bool {
	path := r.URL.Path
	if r.Method == http.MethodOptions || path == apiPath || strings.HasPrefix(path, apiPath+"/") {
		return false
	}
	for _, prefix := range rec.except {
		if strings.HasPrefix(path, prefix) {
			return false
		}
	}

	return true
}

// headers returns the request's headers with lowercase names, as Clockwork
// stores them, and the values of secret ones replaced.
func (rec *recorder) headers(r *web.Request) map[string][]string {
	headers := map[string][]string{"host": {truncate(r.Host)}}
	for name, values := range r.Header {
		name = strings.ToLower(name)
		recorded := make([]string, len(values))
		for i, value := range values {
			if rec.isSecret(name) {
				recorded[i] = redacted
			} else {
				recorded[i] = truncate(withoutQuery(value))
			}
		}
		headers[name] = recorded
	}

	return headers
}

// withoutQuery cuts the query string and fragment off a value that holds a
// URL or a path, such as Referer or X-Original-URL, because they carry
// tokens and signatures. It matches the value rather than a list of header
// names, so a URL in a header this package doesn't know is cut too.
func withoutQuery(value string) string {
	if !strings.HasPrefix(value, "/") && !strings.Contains(value, "://") {
		return value
	}
	if end := strings.IndexAny(value, "?#"); end >= 0 {
		return value[:end]
	}

	return value
}

func (rec *recorder) isSecret(name string) bool {
	if slices.Contains(secretHeaders, name) || slices.Contains(rec.redactHeaders, name) {
		return true
	}
	for _, word := range secretHeaderWords {
		if strings.Contains(name, word) {
			return true
		}
	}

	return false
}
