package generator

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/jamesread/StencilBox/internal/buildconfigs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// gitRun runs git in dir, with a fixed identity so commits work without any git config.
func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	args = append([]string{"-c", "user.name=test", "-c", "user.email=test@example.com"}, args...)
	cmd := exec.CommandContext(context.Background(), "git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %v: %s", args, out)
}

// newDataRepo creates a local bare repo "site-data.git" holding links.yaml, and a working
// clone to commit to it. It returns the bare repo's path and a function that commits a new
// version of links.yaml.
func newDataRepo(t *testing.T, content string) (string, func(string)) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}

	root := t.TempDir()
	bare := filepath.Join(root, "site-data.git")
	work := filepath.Join(root, "work")
	gitRun(t, root, "init", "--bare", "-b", "main", bare)
	gitRun(t, root, "init", "-b", "main", work)

	commit := func(content string) {
		require.NoError(t, os.WriteFile(filepath.Join(work, "links.yaml"), []byte(content), 0o600))
		gitRun(t, work, "add", "links.yaml")
		gitRun(t, work, "commit", "-m", "update links")
		gitRun(t, work, "push", bare, "main")
	}
	commit(content)

	return bare, commit
}

// loadRepoDatafiles runs the clone and data file steps of a build, in the order a build does.
func loadRepoDatafiles(t *testing.T, cfg *buildconfigs.BuildConfig) (*buildRun, bool) {
	t.Helper()
	r := &buildRun{BuildContext: &BuildContext{
		Ctx:           context.Background(),
		BuildConfig:   cfg,
		BuildStatus:   &BuildStatus{},
		UpdateChannel: make(chan string, 100),
		TemplateData:  map[string]any{},
	}}
	ok := r.cloneRepositories() && r.loadDatafiles()
	return r, ok
}

func TestRepoDatafileFollowsNewCommits(t *testing.T) {
	bare, commit := newDataRepo(t, "title: first\n")
	cfg := &buildconfigs.BuildConfig{
		Name:      "site",
		Path:      filepath.Join(t.TempDir(), "site.yaml"),
		Repos:     []buildconfigs.GitRepo{{URL: bare}},
		Datafiles: map[string]string{"site": "repo:site-data/links.yaml"},
	}

	r, ok := loadRepoDatafiles(t, cfg)
	require.True(t, ok, r.BuildStatus.Message)
	assert.Equal(t, map[string]any{"title": "first"}, r.TemplateData["site"], "the first build clones the repo, then reads the file")

	commit("title: second\n")

	r, ok = loadRepoDatafiles(t, cfg)
	require.True(t, ok, r.BuildStatus.Message)
	assert.Equal(t, map[string]any{"title": "second"}, r.TemplateData["site"], "the next build pulls the new commit before reading the file")
}

func TestRepoDatafileRefusesEscapesAtBuild(t *testing.T) {
	bare, _ := newDataRepo(t, "title: first\n")
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "secret.yaml"), []byte("secret: 1\n"), 0o600))
	cfg := &buildconfigs.BuildConfig{
		Name:      "site",
		Path:      filepath.Join(dir, "site.yaml"),
		Repos:     []buildconfigs.GitRepo{{URL: bare}},
		Datafiles: map[string]string{"site": "repo:site-data/../../secret.yaml"},
	}

	r, ok := loadRepoDatafiles(t, cfg)
	assert.False(t, ok, "a path out of the repo fails the build")
	assert.True(t, r.BuildStatus.IsError)
	assert.NotContains(t, r.TemplateData, "site")
}
