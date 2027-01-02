package generator

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// builtinCase renders one built-in template with one of the example data files from
// var/config-skel, the way a build of that example does.
type builtinCase struct {
	template string
	dataKey  string
	dataFile string
	sha256   string
}

// The hashes were recorded before missing keys rendered as empty: with no missing keys in the
// data, the output must not change. The sidebar example has no links.title, so its <title>
// changed from "<no value>" to empty, and nothing else did.
var builtinCases = []builtinCase{
	{"links-homepage", "links", "sites.yml", "8a2f1071fc0718d459445306bf97ff289e5a0e8cff7137a800bfb82a06a1064e"},
	{"links-homepage", "links", "fewer-links.yml", "8ff3b99e3abd824fa961244efa92b0d667815d07cdb0e2b30d5693ae29e09688"},
	{"iframe-sidebar", "links", "sidebar-links.yaml", "d5d0c0667f4264af6514a489a07b3f72b0640f688784ff8ae5e070ca4fdb1c1e"},
	{"status-page", "status", "services.yaml", "69599254168066abc7b5f3ac04883e333a8b68d755725f9e425cd0c624c798aa"},
	{"status-dashboard", "dashboard", "status-dashboard.yaml", "9314905f8e268cff016f55e5cd9e8057976410b95ec375526fc91404eb123756"},
	{"debug", "links", "fewer-links.yml", "c929a64f556544ead5bc1d67cfb164e26cdcd50e40a026b9b3676420351bd621"},
}

func builtinTemplateData(t *testing.T, c builtinCase) map[string]any {
	t.Helper()
	return map[string]any{
		c.dataKey:            loadYAML(t, filepath.Join("..", "..", "..", "var", "config-skel", "buildconfigs", "data", c.dataFile)),
		"hooks":              map[string]string{"head": "<!-- head -->", "body": "<!-- body -->"},
		"buildDate":          "2026-11-16T08:01:00Z",
		"buildDateFormatted": "November 16, 2026 at 8:01 AM UTC",
		"version":            "test",
		"webuiUrl":           "/webui/build-config/example",
	}
}

func renderBuiltin(t *testing.T, name string, data any) string {
	t.Helper()
	tmpl, err := parseTemplateFiles(t.TempDir(), filepath.Join("..", "..", "..", "templates", name, "index.html"))
	require.NoError(t, err)

	var buf bytes.Buffer
	require.NoError(t, tmpl.Execute(&buf, data))
	return buf.String()
}

func TestBuiltinTemplatesRenderExamplesUnchanged(t *testing.T) {
	fixNow(t, time.Date(2026, 11, 16, 8, 0, 0, 0, time.UTC))

	for _, c := range builtinCases {
		out := renderBuiltin(t, c.template, builtinTemplateData(t, c))
		sum := sha256.Sum256([]byte(out))

		assert.NotContains(t, out, "<no value>", c.template+" "+c.dataFile)
		assert.Equal(t, c.sha256, hex.EncodeToString(sum[:]), c.template+" "+c.dataFile)
	}
}

// With no data files at all, every key a template reads is missing: it must still render, and
// show nothing where the data would be.
func TestBuiltinTemplatesRenderWithMissingData(t *testing.T) {
	for _, name := range []string{"links-homepage", "iframe-sidebar", "status-page", "status-dashboard", "debug"} {
		out := renderBuiltin(t, name, map[string]any{})
		assert.NotContains(t, out, "<no value>", name)
	}
}
