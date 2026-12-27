package clientapi

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"connectrpc.com/connect"
	pb "github.com/jamesread/StencilBox/gen/StencilBox/clientapi/v1"
	"github.com/jamesread/StencilBox/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// API and MCP clients never call Init, so templates must be loaded when the server starts.
func TestTemplatesAreLoadedWithoutInit(t *testing.T) {
	configDir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(configDir, "buildconfigs"), 0o750))
	config.SetConfigDir(configDir)
	t.Cleanup(func() { config.SetConfigDir("") })

	templates := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(templates, "my-template"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(templates, "my-template", "index.html"), []byte("<html></html>"), 0o600))
	t.Setenv("STENCILBOX_TEMPLATES_DIR", templates)
	t.Setenv("STENCILBOX_OUTPUT_DIR", t.TempDir())
	t.Setenv("STENCILBOX_STATE_DIR", t.TempDir())

	api := NewServer(nil, nil)
	t.Cleanup(func() { api.watcherCancel(); api.buildCancel(); api.builds.Wait() })

	res, err := api.GetTemplates(context.Background(), connect.NewRequest(&pb.GetTemplatesRequest{}))
	require.NoError(t, err)

	names := []string{}
	for _, template := range res.Msg.GetTemplates() {
		names = append(names, template.GetName())
	}
	assert.Contains(t, names, "my-template")
}
