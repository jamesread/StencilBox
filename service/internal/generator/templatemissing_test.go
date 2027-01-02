package generator

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func renderText(t *testing.T, text string, data any) string {
	t.Helper()
	tmpl, err := parseTemplateText(t.TempDir(), text)
	require.NoError(t, err)

	var buf bytes.Buffer
	require.NoError(t, tmpl.Execute(&buf, data))
	return buf.String()
}

func TestMissingKeysRenderEmpty(t *testing.T) {
	data := map[string]any{
		"m":     map[string]any{},
		"hooks": map[string]string{"head": "h"},
		"null":  nil,
	}

	cases := map[string]string{
		`[{{ .sub }}]`:            "[]",
		`[{{ .null }}]`:           "[]",
		`[{{ .m.sub }}]`:          "[]",
		`[{{ .a.b.c }}]`:          "[]",
		`[{{ .hooks.missing }}]`:  "[]",
		`[{{ .missing | html }}]`: "[]",
		`[{{ html .missing }}]`:   "[]",
		`[{{ .missing | js }}{{ .missing | urlquery }}]`:     "[]",
		`[{{ $x := .missing }}{{ $x }}]`:                     "[]",
		`[{{ if eq .missing "x" }}y{{ else }}n{{ end }}]`:    "[n]",
		`[{{ if ne .missing "x" }}y{{ else }}n{{ end }}]`:    "[y]",
		`[{{ if eq .a.b "x" }}y{{ else }}n{{ end }}]`:        "[n]",
		`[{{ with .missing }}x{{ else }}none{{ end }}]`:      "[none]",
		`[{{ range .m }}{{ .missing }}{{ else }}-{{ end }}]`: "[-]",
	}

	for text, want := range cases {
		assert.Equal(t, want, renderText(t, text, data), text)
	}
}

func TestPresentValuesRenderAsBefore(t *testing.T) {
	data := map[string]any{
		"zero": 0, "no": false, "empty": "", "text": "<b>", "list": []any{1, "a"},
		"m": map[string]any{"n": 1.5},
	}

	cases := map[string]string{
		`{{ .zero }}|{{ .no }}|[{{ .empty }}]|{{ .m.n }}`:                "0|false|[]|1.5",
		`{{ .text }}|{{ .text | html }}|{{ html .text }}`:                "<b>|&lt;b&gt;|&lt;b&gt;",
		`{{ .list }}|{{ .m }}|{{ printf "%v" .zero }}`:                   "[1 a]|map[n:1.5]|0",
		`{{ if eq .zero 0 }}y{{ end }}{{ if eq .text "<b>" }}y{{ end }}`: "yy",
	}

	for text, want := range cases {
		assert.Equal(t, want, renderText(t, text, data), text)
	}
}

func TestDataCanContainNoValueText(t *testing.T) {
	assert.Equal(t, "<no value>", renderText(t, `{{ .s }}`, map[string]any{"s": "<no value>"}))
}

func TestMissingKeysInDefinedTemplates(t *testing.T) {
	out := renderText(t, `{{ define "x" }}[{{ .missing }}]{{ end }}{{ template "x" . }}{{ block "y" . }}({{ .gone }}){{ end }}`, map[string]any{})
	assert.Equal(t, "[]()", out)
}
