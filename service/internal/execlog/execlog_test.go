package execlog

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/jamesread/golure/pkg/easyexec"
)

func failingCommand(t *testing.T) (Command, *easyexec.ExecResult) {
	t.Helper()

	script := "for i in $(seq 1 30); do echo line$i; done; exit 3"
	req := &easyexec.ExecRequest{Executable: "sh", Args: []string{"-c", script}, Timeout: 10}
	cmd := Command{BuildConfig: "homepage", Step: "vite", Command: CommandLine(req.Executable, req.Args)}

	return cmd, easyexec.ExecWithRequest(req)
}

func TestCheckFailingCommand(t *testing.T) {
	t.Parallel()

	cmd, res := failingCommand(t)
	err := Check(cmd, res)

	var failure *Failure
	if !errors.As(err, &failure) {
		t.Fatalf("Check() = %v, want *Failure", err)
	}
	if failure.ExitCode != 3 || failure.Step != "vite" || failure.BuildConfig != "homepage" {
		t.Fatalf("failure = %+v, want exit 3, step vite, build config homepage", failure)
	}

	lines := strings.Split(failure.OutputTail, "\n")
	if len(lines) != OutputTailLines || lines[0] != "line11" || lines[len(lines)-1] != "line30" {
		t.Fatalf("output tail = %q, want line11..line30", failure.OutputTail)
	}

	if _, ok := errors.AsType[*exec.ExitError](err); !ok {
		t.Fatalf("Check() error does not wrap *exec.ExitError: %v", err)
	}

	msg := err.Error()
	for _, want := range []string{"vite failed", "build config homepage", "sh -c", "exit code 3"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("error %q does not contain %q", msg, want)
		}
	}
}

func TestCheckSuccess(t *testing.T) {
	t.Parallel()

	res := easyexec.ExecWithRequest(&easyexec.ExecRequest{Executable: "true", Timeout: 10})
	if err := Check(Command{Step: "test", Command: "true"}, res); err != nil {
		t.Fatalf("Check() = %v, want nil", err)
	}
}

func TestCheckMissingExecutable(t *testing.T) {
	t.Parallel()

	res := easyexec.ExecWithRequest(&easyexec.ExecRequest{Executable: "stencilbox-no-such-command", Timeout: 10})
	if err := Check(Command{Step: "test", Command: "stencilbox-no-such-command"}, res); err == nil {
		t.Fatal("Check() = nil for a missing executable")
	}
}

func TestCheckNilResult(t *testing.T) {
	t.Parallel()

	if err := Check(Command{Step: "test"}, nil); err == nil {
		t.Fatal("Check(nil) = nil, want error")
	}
}

func TestFailureErrorWithoutBuildConfig(t *testing.T) {
	t.Parallel()

	f := &Failure{Command: Command{Step: "git-pull", Command: "git pull"}, ExitCode: 1, Err: fmt.Errorf("exit status 1")}
	want := "git-pull failed: git pull: exit code 1: exit status 1"
	if got := f.Error(); got != want {
		t.Fatalf("Error() = %q, want %q", got, want)
	}
}

func TestTail(t *testing.T) {
	t.Parallel()

	tests := []struct {
		output string
		want   string
	}{
		{"", ""},
		{"a\nb\nc\n\n", "b\nc"},
		{"a", "a"},
	}
	for _, tt := range tests {
		if got := Tail(tt.output, 2); got != tt.want {
			t.Errorf("Tail(%q, 2) = %q, want %q", tt.output, got, tt.want)
		}
	}
}
