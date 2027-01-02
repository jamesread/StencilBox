package generator

import (
	"strings"
	"testing"
)

func TestSummarizeTemplateData(t *testing.T) {
	t.Parallel()

	data := map[string]any{
		"links":    map[string]any{"title": "secret-host.example", "categories": []any{}},
		"services": []any{"10.0.0.1", "10.0.0.2", "10.0.0.3"},
		"title":    "hello",
		"count":    3,
	}

	got := summarizeTemplateData(data)
	want := "count=int, links=map(2 keys), services=list(3 items), title=string(5 bytes)"
	if got != want {
		t.Fatalf("summarizeTemplateData() = %q, want %q", got, want)
	}

	for _, leaked := range []string{"secret-host", "10.0.0.1", "hello"} {
		if strings.Contains(got, leaked) {
			t.Fatalf("summary leaks data value %q: %q", leaked, got)
		}
	}
}

func TestSummarizeTemplateDataEmpty(t *testing.T) {
	t.Parallel()

	if got := summarizeTemplateData(map[string]any{}); got != "" {
		t.Fatalf("summarizeTemplateData(empty) = %q, want empty", got)
	}
}
