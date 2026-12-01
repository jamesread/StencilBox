package clientapi

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExternalBuildURL(t *testing.T) {
	t.Setenv("STENCILBOX_BUILD_URL_BASE", "")
	assert.Empty(t, externalBuildURL("homepage"), "no base: the web UI uses its own address")

	t.Setenv("STENCILBOX_BUILD_URL_BASE", "https://sites.example.com/")
	assert.Equal(t, "https://sites.example.com/homepage", externalBuildURL("homepage"))
	assert.Equal(t, "https://sites.example.com/a/b", externalBuildURL("/a/b/"))
	assert.Empty(t, externalBuildURL(""))
}

func TestHasBuild(t *testing.T) {
	base := t.TempDir()
	assert.False(t, hasBuild(base, "homepage"), "missing")

	require.NoError(t, os.MkdirAll(filepath.Join(base, "homepage"), 0o750))
	assert.False(t, hasBuild(base, "homepage"), "empty")

	require.NoError(t, os.WriteFile(filepath.Join(base, "homepage", "index.html"), []byte("hi"), 0o600))
	assert.True(t, hasBuild(base, "homepage"))

	assert.False(t, hasBuild(base, ""), "no output dir")
	assert.False(t, hasBuild(base, "../outside"), "outside the output directory")
}
