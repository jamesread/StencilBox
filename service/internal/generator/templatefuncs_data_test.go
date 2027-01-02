package generator

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestToJSONCannotLeaveAScriptElement(t *testing.T) {
	out, err := toJSON(map[string]any{"name": "</script><script>alert(1)</script><!-- & \u2028"})
	require.NoError(t, err)

	for _, bad := range []string{"<", ">", "&", "\u2028"} {
		assert.NotContains(t, out, bad)
	}

	var back map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &back))
	assert.Equal(t, "</script><script>alert(1)</script><!-- & \u2028", back["name"], "the text survives a round trip")
}

func TestToJSONReadsYAMLDataFiles(t *testing.T) {
	var data any
	require.NoError(t, yaml.Unmarshal([]byte("title: Hi\ncounts:\n  1: one\nitems: [a, 2, true]\n"), &data))

	out, err := toJSON(data)
	require.NoError(t, err)
	assert.JSONEq(t, `{"title":"Hi","counts":{"1":"one"},"items":["a",2,true]}`, out)
}

func TestDefault(t *testing.T) {
	assert.Equal(t, "Untitled", defaultValue("Untitled", nil))
	assert.Equal(t, "Untitled", defaultValue("Untitled", ""))
	assert.Equal(t, "none", defaultValue("none", []any{}))
	assert.Equal(t, "Home", defaultValue("Untitled", "Home"))
	assert.Equal(t, 0, defaultValue(5, 0), "0 is a value")
	assert.Equal(t, false, defaultValue(true, false), "false is a value")
}

func TestHas(t *testing.T) {
	m := map[string]any{"children": nil, "name": "x"}
	assert.True(t, has(m, "children"), "a key with an empty value is still there")
	assert.True(t, has(m, "name"))
	assert.False(t, has(m, "missing"))
	assert.False(t, has(nil, "name"))
	assert.False(t, has("text", "name"))
	assert.True(t, has(map[any]any{"k": 1}, "k"))
}

func TestDataFuncsInATemplate(t *testing.T) {
	tmpl, err := getNewTemplater(t.TempDir()).Parse(
		`<script type="application/json">{{ .map | toJSON }}</script>` +
			`{{ .map.title | default "Untitled" }}|{{ .map.missing | default "Untitled" }}|{{ has .map "title" }}`)
	require.NoError(t, err)

	var buf bytes.Buffer
	require.NoError(t, tmpl.Execute(&buf, map[string]any{"map": map[string]any{"title": "<b>Lab</b>"}}))
	assert.Equal(t, `<script type="application/json">{"title":"\u003cb\u003eLab\u003c/b\u003e"}</script><b>Lab</b>|Untitled|true`, buf.String())
}
