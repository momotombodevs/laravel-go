package clockwork

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"time"
)

// logRecorder is an slog.Handler that adds each record logged with a
// recorded request's context to that request's log. It asks for debug
// records whatever LOG_LEVEL says, as Clockwork shows them all; the
// application's own handler still filters what it writes.
type logRecorder struct {
	scope []groupOrAttrs
}

type groupOrAttrs struct {
	group string
	attrs []slog.Attr
}

func (h logRecorder) Enabled(ctx context.Context, level slog.Level) bool {
	return level >= slog.LevelDebug && collectorFrom(ctx) != nil
}

func (h logRecorder) Handle(ctx context.Context, record slog.Record) error {
	c := collectorFrom(ctx)
	if c == nil || slices.Contains(droppedLines, record.Message) {
		return nil
	}

	fields := map[string]any{}
	current := fields
	for _, scope := range h.scope {
		if scope.group != "" {
			group := map[string]any{}
			current[scope.group] = group
			current = group

			continue
		}
		addAttrs(current, scope.attrs)
	}
	record.Attrs(func(attr slog.Attr) bool {
		addAttr(current, attr)

		return true
	})

	c.addLog(logEntry{
		Message: truncate(record.Message),
		Context: fields,
		Level:   levelName(record.Level),
		Time:    seconds(c.now()),
	})

	return nil
}

func (h logRecorder) WithAttrs(attrs []slog.Attr) slog.Handler {
	if len(attrs) == 0 {
		return h
	}

	return logRecorder{scope: append(h.scope[:len(h.scope):len(h.scope)], groupOrAttrs{attrs: attrs})}
}

func (h logRecorder) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}

	return logRecorder{scope: append(h.scope[:len(h.scope):len(h.scope)], groupOrAttrs{group: name})}
}

// droppedLines are Laravel's own lines that Clockwork leaves out: its line
// for each query, which the Database tab already shows, and the log mailer's
// and log SMS sender's previews, which hold whole messages such as password
// reset links. They match by message alone, so a renamed attribute in a
// later Laravel release can't let a preview through.
var droppedLines = []string{"query", "mail logged", "mail logged html", "SMS logged", "SMS logged text"}

func levelName(level slog.Level) string {
	switch {
	case level < slog.LevelInfo:
		return "debug"
	case level < slog.LevelWarn:
		return "info"
	case level < slog.LevelError:
		return "warning"
	}

	return "error"
}

func addAttrs(into map[string]any, attrs []slog.Attr) {
	for _, attr := range attrs {
		addAttr(into, attr)
	}
}

func addAttr(into map[string]any, attr slog.Attr) {
	value := attr.Value.Resolve()
	if value.Kind() != slog.KindGroup {
		if attr.Key != "" {
			into[attr.Key] = jsonValue(value)
		}

		return
	}

	attrs := value.Group()
	switch {
	case len(attrs) == 0:
	case attr.Key == "":
		addAttrs(into, attrs)
	default:
		group := map[string]any{}
		addAttrs(group, attrs)
		into[attr.Key] = group
	}
}

// jsonValue turns a log value into one that encoding/json always accepts,
// so a value of any type can't stop the request from being stored.
func jsonValue(value slog.Value) any {
	switch value.Kind() {
	case slog.KindString:
		return truncate(value.String())
	case slog.KindInt64:
		return value.Int64()
	case slog.KindUint64:
		return value.Uint64()
	case slog.KindFloat64:
		if f := value.Float64(); !math.IsNaN(f) && !math.IsInf(f, 0) {
			return f
		}
	case slog.KindBool:
		return value.Bool()
	case slog.KindTime:
		return value.Time().Format(time.RFC3339Nano)
	case slog.KindAny:
		switch v := value.Any().(type) {
		case error, fmt.Stringer:
			return truncate(fmt.Sprint(v))
		default:
			encoded, err := json.Marshal(v)
			if err == nil && len(encoded) <= maxTextLength {
				return json.RawMessage(encoded)
			}
		}
	}

	return truncate(value.String())
}
