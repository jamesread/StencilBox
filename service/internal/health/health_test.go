package health

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/jamesread/StencilBox/internal/buildconfigs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildConfigErrorsCheck(t *testing.T) {
	check := BuildConfigErrorsCheck{BuildConfigs: func() map[string]*buildconfigs.BuildConfig {
		return map[string]*buildconfigs.BuildConfig{
			"ok":       {Name: "ok"},
			"my links": {Name: "my links", ErrorMessage: "bad yaml", Path: "/x.yaml"},
		}
	}}
	issues, err := check.Run(context.Background())
	require.NoError(t, err)
	require.Len(t, issues, 1)
	assert.Equal(t, "buildconfig:my links", issues[0].Key)
	assert.Equal(t, "/build-config/my%20links", issues[0].Link)
}

func TestOutputDirWritableCheck(t *testing.T) {
	dir := t.TempDir()
	issues, err := OutputDirWritableCheck{Dir: dir}.Run(context.Background())
	require.NoError(t, err)
	assert.Empty(t, issues)

	issues, err = OutputDirWritableCheck{Dir: filepath.Join(dir, "not-yet")}.Run(context.Background())
	require.NoError(t, err)
	assert.Empty(t, issues, "builds create a missing directory")

	file := filepath.Join(dir, "file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))
	issues, err = OutputDirWritableCheck{Dir: file}.Run(context.Background())
	require.NoError(t, err)
	assert.Len(t, issues, 1, "not a directory")
}

func TestBuildURLBaseCheck(t *testing.T) {
	run := func(v string) int {
		issues, err := BuildURLBaseCheck{Getenv: func(string) string { return v }}.Run(context.Background())
		require.NoError(t, err)
		return len(issues)
	}
	assert.Equal(t, 0, run(""))
	assert.Equal(t, 0, run("https://sites.example.com"))
	assert.Equal(t, 1, run("sites.example.com"))
	assert.Equal(t, 1, run("ftp://sites.example.com"))
}

func TestDefaultChecksWithoutDatabase(t *testing.T) {
	ids := map[string]bool{}
	for _, c := range DefaultChecks(Deps{Getenv: func(string) string { return "" }}) {
		ids[c.ID()] = true
	}
	assert.True(t, ids["database.disabled"])
	assert.False(t, ids["security.default_admin_password"])
}
