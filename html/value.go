package html

import (
	"fmt"
	"reflect"
	"time"
)

// display and chosen copy Laravel's old, selected, and checked view helpers,
// so a form a handler builds shows the same values as one a view builds.
func display(value any) string {
	switch value := value.(type) {
	case nil:
		return ""
	case string:
		return value
	}
	if v := reflect.ValueOf(value); v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return ""
		}

		return display(v.Elem().Interface())
	}

	return fmt.Sprint(value)
}

func chosen(old any, submitted bool, want string, current any) bool {
	if submitted {
		return matches(old, want)
	}
	if checked, isBool := current.(bool); isBool {
		return checked
	}

	return matches(current, want)
}

func matches(choice any, want string) bool {
	items := reflect.ValueOf(choice)
	if items.Kind() != reflect.Slice || items.Type().Elem().Kind() == reflect.Uint8 {
		return display(choice) == want
	}
	for i := range items.Len() {
		if display(items.Index(i).Interface()) == want {
			return true
		}
	}

	return false
}

// formatFor formats a time in the layout of the input type, since a date
// input shows nothing for a value in any other layout.
func formatFor(typ string, value any) any {
	var t time.Time
	switch value := value.(type) {
	case time.Time:
		t = value
	case *time.Time:
		if value == nil {
			return nil
		}
		t = *value
	default:
		return value
	}

	layout, ok := map[string]string{
		"date":           time.DateOnly,
		"datetime-local": "2006-01-02T15:04",
		"time":           "15:04",
		"month":          "2006-01",
	}[typ]
	switch {
	case t.IsZero():
		return nil
	case !ok:
		return value
	}

	return t.Format(layout)
}
