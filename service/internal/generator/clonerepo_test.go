package generator

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jamesread/StencilBox/internal/buildconfigs"
	"github.com/jamesread/StencilBox/internal/execlog"
)

func TestCloneRepoFailureNamesBuildConfigAndCommand(t *testing.T) {
	t.Parallel()

	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}

	missing := "file://" + filepath.Join(t.TempDir(), "no-such-repo.git")
	repo := buildconfigs.GitRepo{URL: missing}

	err := cloneRepo(context.Background(), "homepage", repo, t.TempDir())

	var failure *execlog.Failure
	if !errors.As(err, &failure) {
		t.Fatalf("cloneRepo() = %v, want *execlog.Failure", err)
	}
	if failure.BuildConfig != "homepage" || failure.Step != "git-clone" {
		t.Fatalf("failure = %+v, want build config homepage, step git-clone", failure)
	}
	if failure.ExitCode == 0 {
		t.Fatal("failure exit code is 0")
	}
	if !strings.Contains(failure.Command.Command, "git clone -b main "+missing) {
		t.Fatalf("command = %q, want the git clone command", failure.Command.Command)
	}
	if failure.OutputTail == "" {
		t.Fatal("failure has no output tail")
	}
}

func TestBuildCommand(t *testing.T) {
	t.Parallel()

	bctx := &BuildContext{BuildConfig: &buildconfigs.BuildConfig{Name: "homepage"}}
	cmd := buildCommand(bctx, "vite", viteRequest("/tmp", "/out", 10))

	if cmd.BuildConfig != "homepage" || cmd.Step != "vite" || cmd.Command != "vite build --outDir /out --base ./" {
		t.Fatalf("buildCommand() = %+v", cmd)
	}
}
