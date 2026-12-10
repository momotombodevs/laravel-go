package clockwork

import (
	"context"
	"runtime"
	"strings"

	"go.laravel.com/db"
)

// RecordQuery adds a query to the Clockwork recording of the request that
// ran it, and does nothing for queries outside a recorded request. A package
// can't add a query listener, so set it as the application's listener in
// bootstrap/app.go:
//
//	QueryListener: clockwork.RecordQuery,
//
// Queries keep their placeholders: Laravel never passes bound values to
// listeners.
func RecordQuery(ctx context.Context, q db.ExecutedQuery) {
	c := collectorFrom(ctx)
	if c == nil {
		return
	}
	file, line := queryCaller()
	c.addQuery(query{
		Query:      truncate(q.SQL),
		Duration:   milliseconds(q.Duration),
		Connection: q.Connection,
		Time:       seconds(c.now().Add(-q.Duration)),
		File:       file,
		Line:       line,
	})
}

// queryCaller returns the first frame below Laravel's database code, which
// is where the application ran the query. Frames above Laravel's, such as a
// listener that wraps RecordQuery, are skipped too.
func queryCaller() (string, int) {
	var pcs [64]uintptr
	frames := runtime.CallersFrames(pcs[:runtime.Callers(2, pcs[:])])
	inLaravel := false
	for {
		frame, more := frames.Next()
		switch {
		case strings.HasPrefix(frame.Function, "go.laravel.com/"):
			inLaravel = true
		case inLaravel && !isRuntimeFrame(frame.Function):
			return frame.File, frame.Line
		}
		if !more {
			return "", 0
		}
	}
}

func isRuntimeFrame(function string) bool {
	for _, prefix := range []string{"runtime.", "database/sql.", "iter."} {
		if strings.HasPrefix(function, prefix) {
			return true
		}
	}

	return false
}
