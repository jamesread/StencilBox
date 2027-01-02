package generator

import (
	"fmt"
	"sort"
	"strings"
)

// summarizeTemplateData describes template data briefly, without its contents, for info-level
// logs: each top-level key with the kind and size of its value. Data files can be large and hold
// hostnames and addresses, so the full data is only logged at debug level.
func summarizeTemplateData(data map[string]any) string {
	keys := make([]string, 0, len(data))
	for key := range data {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, key+"="+describeValue(data[key]))
	}

	return strings.Join(parts, ", ")
}

func describeValue(v any) string {
	switch val := v.(type) {
	case map[string]any:
		return fmt.Sprintf("map(%d keys)", len(val))
	case []any:
		return fmt.Sprintf("list(%d items)", len(val))
	case string:
		return fmt.Sprintf("string(%d bytes)", len(val))
	default:
		return fmt.Sprintf("%T", v)
	}
}
