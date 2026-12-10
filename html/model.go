package html

import (
	"reflect"
	"strconv"
	"strings"
)

// lookup matches struct fields by their json tag, as Laravel binds a form's
// input, so a field's name finds the model value it was bound from.
func lookup(model any, path string) (any, bool) {
	if model == nil {
		return nil, false
	}

	v := reflect.ValueOf(model)
	for key := range strings.SplitSeq(path, ".") {
		for v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface {
			if v.IsNil() {
				return nil, false
			}
			v = v.Elem()
		}

		var ok bool
		switch v.Kind() {
		case reflect.Struct:
			v, ok = structField(v, key)
		case reflect.Map:
			v, ok = mapItem(v, key)
		case reflect.Slice, reflect.Array:
			v, ok = sliceItem(v, key)
		}
		if !ok {
			return nil, false
		}
	}

	return v.Interface(), true
}

func structField(v reflect.Value, key string) (reflect.Value, bool) {
	var byName reflect.Value
	for _, field := range reflect.VisibleFields(v.Type()) {
		if !field.IsExported() {
			continue
		}
		name, tagged := tagName(field)
		switch {
		case name == "-":
			continue
		case tagged && name == key:
			return fieldAt(v, field.Index)
		case !tagged && !field.Anonymous && !byName.IsValid() && strings.EqualFold(field.Name, key):
			byName, _ = fieldAt(v, field.Index)
		}
	}

	return byName, byName.IsValid()
}

func tagName(field reflect.StructField) (string, bool) {
	for _, tag := range []string{"form", "json"} {
		name, _, _ := strings.Cut(field.Tag.Get(tag), ",")
		if name != "" {
			return name, true
		}
	}

	return "", false
}

func fieldAt(v reflect.Value, index []int) (reflect.Value, bool) {
	field, err := v.FieldByIndexErr(index)

	return field, err == nil
}

func mapItem(v reflect.Value, key string) (reflect.Value, bool) {
	if v.Type().Key().Kind() != reflect.String {
		return reflect.Value{}, false
	}
	item := v.MapIndex(reflect.ValueOf(key).Convert(v.Type().Key()))

	return item, item.IsValid()
}

func sliceItem(v reflect.Value, key string) (reflect.Value, bool) {
	i, err := strconv.Atoi(key)
	if err != nil || i < 0 || i >= v.Len() {
		return reflect.Value{}, false
	}

	return v.Index(i), true
}
