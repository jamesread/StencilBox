package generator

import (
	"bytes"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	environmentMapTemplate = filepath.Join("..", "..", "..", "templates", "environment-map", "index.html")
	environmentMapExample  = filepath.Join("..", "..", "..", "var", "config-skel", "buildconfigs", "data", "environment-map.yaml")
)

func renderEnvironmentMap(t *testing.T, m any) string {
	t.Helper()
	tmpl, err := getNewTemplater(t.TempDir()).ParseFiles(environmentMapTemplate)
	require.NoError(t, err)

	var buf bytes.Buffer
	require.NoError(t, tmpl.Execute(&buf, map[string]any{
		"map":                m,
		"hooks":              map[string]string{"head": "", "body": ""},
		"buildDateFormatted": "January 2, 2027 at 9:00 AM UTC",
		"webuiUrl":           "/webui/",
	}))
	return buf.String()
}

func TestEnvironmentMapExample(t *testing.T) {
	out := renderEnvironmentMap(t, loadYAML(t, environmentMapExample))

	assert.NotContains(t, out, "<no value>")
	assert.Contains(t, out, "<title>Example Corp environment map</title>")
	assert.Equal(t, 39, strings.Count(out, "data-n="), "every box and item in the example is drawn")
	assert.Contains(t, out, `data-group="Kubernetes"`)
	assert.Contains(t, out, `<i data-id="addons" data-color="orange" data-about="The add-ons bundle, applied by GitOps"></i>`)
	assert.Contains(t, out, `<template id="domaindata" data-default="Infrastructure">`)
	assert.Contains(t, out, `data-from="orders-api@shop" data-to="orders-db"`)
	assert.Contains(t, out, `class="b vm off"`, "a powered-off VM is marked")
}

func TestEnvironmentMapEscapesDataFileText(t *testing.T) {
	out := renderEnvironmentMap(t, map[string]any{
		"title": "<script>alert(1)</script>",
		"sites": []any{map[string]any{"type": "site", "name": `"><img src=x onerror=alert(1)>`, "children": []any{
			map[string]any{"type": "item", "name": "a", "info": map[string]any{"<b>k</b>": "<i>v</i>"}},
		}}},
		"origins": []any{map[string]any{"id": "x", "color": `blue"><script>`, "label": "<b>x</b>"}},
	})

	for _, bad := range []string{"<script>alert", "<img", "<b>k</b>", "<i>v</i>", `blue"><script>`, "<b>x</b>"} {
		assert.NotContains(t, out, bad)
	}
}

func TestEnvironmentMapDefaults(t *testing.T) {
	out := renderEnvironmentMap(t, map[string]any{"title": "Empty"})

	assert.Contains(t, out, "<title>Environment map</title>")
	assert.NotContains(t, out, `class="key"`, "no legend without origins")
	assert.Contains(t, out, `data-default="Infrastructure"`)
}

// The example ships in the config skeleton of every install, so it must stay made up: only
// documentation addresses (RFC 5737) and example domains (RFC 2606).
func TestEnvironmentMapExampleIsFictional(t *testing.T) {
	for _, path := range []string{environmentMapTemplate, environmentMapExample} {
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		text := string(raw)

		for _, ip := range regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}\b`).FindAllString(text, -1) {
			addr, err := netip.ParseAddr(ip)
			if err != nil {
				continue
			}
			assert.True(t, isDocumentationAddr(addr), "%s: %s is not a documentation address", path, ip)
		}

		for _, u := range regexp.MustCompile(`https?://[^\s"'<>]+`).FindAllString(text, -1) {
			assert.Fail(t, "the example must not link anywhere", "%s: %s", path, u)
		}
	}

	raw, err := os.ReadFile(environmentMapExample)
	require.NoError(t, err)
	for _, host := range regexp.MustCompile(`(?i)\b[a-z0-9-]+(?:\.[a-z0-9-]+)*\.[a-z]{2,}\b`).FindAllString(string(raw), -1) {
		assert.Regexp(t, `(?i)(^|\.)example\.(com|org|net)$`, host, "only example domains in the example data")
	}
}

func isDocumentationAddr(a netip.Addr) bool {
	for _, p := range []string{"192.0.2.0/24", "198.51.100.0/24", "203.0.113.0/24"} {
		if netip.MustParsePrefix(p).Contains(a) {
			return true
		}
	}
	return false
}
