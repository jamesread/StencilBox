package generator

import (
	"encoding/json"
	"fmt"
	"reflect"
)

// toJSON writes a value from a data file as JSON, so page scripts can read the data directly:
//
//	<script type="application/json" id="data">{{ .map | toJSON }}</script>
//
// <, > and & are written as \u003c, \u003e and \u0026 (and U+2028 and U+2029 as escapes), so
// the result cannot close the script element or start a comment, whatever the data file holds.
// Read it with JSON.parse(document.getElementById("data").textContent). It is not for putting
// data inside an executable <script> or an HTML attribute.
func toJSON(v any) (string, error) {
	b, err := json.Marshal(jsonSafe(v))
	if err != nil {
		return "", fmt.Errorf("toJSON: %w", err)
	}
	return string(b), nil
}

// jsonSafe turns maps with non-string keys, which YAML allows (eg `1: one`), into maps with
// string keys, which JSON needs.
func jsonSafe(v any) any {
	switch t := v.(type) {
	case map[any]any:
		return jsonSafeMap(stringKeys(t))
	case map[string]any:
		return jsonSafeMap(t)
	case []any:
		out := make([]any, len(t))
		for i, val := range t {
			out[i] = jsonSafe(val)
		}
		return out
	}
	return v
}

func stringKeys(m map[any]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, val := range m {
		out[fmt.Sprint(k)] = val
	}
	return out
}

func jsonSafeMap(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, val := range m {
		out[k] = jsonSafe(val)
	}
	return out
}

// defaultValue returns fallback when v is missing or empty (nil, "", or an empty list or map),
// and v otherwise, eg {{ .title | default "Untitled" }}. 0 and false are kept: they are values.
func defaultValue(fallback, v any) any {
	if isEmpty(v) {
		return fallback
	}
	return v
}

func isEmpty(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.String, reflect.Slice, reflect.Map, reflect.Array:
		return rv.Len() == 0
	case reflect.Pointer, reflect.Interface:
		return rv.IsNil()
	}
	return false
}

// has reports whether a map from a data file has key, even when its value is empty, eg
// {{ if has . "children" }}. Anything that is not a map has no keys.
func has(m any, key string) bool {
	rv := reflect.ValueOf(m)
	if rv.Kind() != reflect.Map || rv.Type().Key().Kind() != reflect.String && rv.Type().Key().Kind() != reflect.Interface {
		return false
	}
	return rv.MapIndex(reflect.ValueOf(key).Convert(rv.Type().Key())).IsValid()
}
