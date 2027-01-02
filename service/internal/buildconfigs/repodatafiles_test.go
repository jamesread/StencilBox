package buildconfigs

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func repoDatafileConfig(t *testing.T) (*BuildConfig, string) {
	t.Helper()
	dir := t.TempDir()
	cfg := &BuildConfig{
		Path:  filepath.Join(dir, "site.yaml"),
		Repos: []GitRepo{{URL: "https://example.com/org/site-data.git"}},
	}
	repoRoot := filepath.Join(dir, "repos", "site-data")
	require.NoError(t, os.MkdirAll(filepath.Join(repoRoot, "data"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(repoRoot, "data", "links.yaml"), []byte("links: []\n"), 0o600))
	return cfg, dir
}

func TestGitRepoDirName(t *testing.T) {
	assert.Equal(t, "site-data", GitRepo{URL: "https://example.com/org/site-data.git"}.DirName())
	assert.Equal(t, "site-data", GitRepo{URL: "https://example.com/org/site-data/"}.DirName())
	assert.Equal(t, "site-data", GitRepo{URL: "git@example.com:org/site-data.git"}.DirName())
}

func TestResolveDatafile(t *testing.T) {
	cfg, dir := repoDatafileConfig(t)

	got, err := ResolveDatafile(cfg, "data/links.yaml")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dir, "data", "links.yaml"), got, "plain paths are relative to the build config")

	got, err = ResolveDatafile(cfg, "repo:site-data/data/links.yaml")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dir, "repos", "site-data", "data", "links.yaml"), got)
}

func TestResolveDatafileRefusesEscapes(t *testing.T) {
	cfg, dir := repoDatafileConfig(t)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "secret.yaml"), []byte("x: 1\n"), 0o600))
	require.NoError(t, os.Symlink(filepath.Join(dir, "secret.yaml"), filepath.Join(dir, "repos", "site-data", "out.yaml")))

	for _, datafile := range []string{
		"repo:other/data/links.yaml",
		"repo:/data/links.yaml",
		"repo:site-data",
		"repo:site-data/",
		"repo:site-data/..",
		"repo:site-data/../../secret.yaml",
		"repo:site-data/data/../../../secret.yaml",
		"repo:site-data//etc/passwd",
		"repo:site-data/out.yaml",
	} {
		_, err := ResolveDatafile(cfg, datafile)
		assert.ErrorIs(t, err, ErrInvalid, "%s must be refused", datafile)
	}
}

func TestResolveDatafileBeforeClone(t *testing.T) {
	cfg := &BuildConfig{Path: filepath.Join(t.TempDir(), "site.yaml"), Repos: []GitRepo{{URL: "https://example.com/site-data.git"}}}

	got, err := ResolveDatafile(cfg, "repo:site-data/links.yaml")
	require.NoError(t, err, "a repo not cloned yet resolves, so the first build can clone it")
	assert.Equal(t, filepath.Join(RepoStorageDir(cfg), "site-data", "links.yaml"), got)
}

func TestDatafileRepo(t *testing.T) {
	cfg, _ := repoDatafileConfig(t)

	assert.Equal(t, "site-data", DatafileRepo(cfg, "repo:site-data/data/links.yaml"))
	assert.Equal(t, "site-data", DatafileRepo(cfg, "repos/site-data/data/links.yaml"), "plain paths into the clone directory count")
	assert.Empty(t, DatafileRepo(cfg, "data/links.yaml"))
	assert.Empty(t, DatafileRepo(cfg, "repos"))
	assert.Empty(t, DatafileRepo(cfg, "../repos/site-data/links.yaml"))
}
