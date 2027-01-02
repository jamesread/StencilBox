// Package execlog reports failed external commands (git, vite) with enough context to diagnose
// them from the logs alone: which build config, which step, the command, its exit code and the
// end of its output.
package execlog

import (
	"fmt"
	"strings"

	"github.com/jamesread/golure/pkg/easyexec"
	log "github.com/sirupsen/logrus"
)

// OutputTailLines is how many lines of a failed command's output are kept.
const OutputTailLines = 20

// Command names a command run as one step of a build.
type Command struct {
	// BuildConfig is the build config the command ran for; empty when it ran for none.
	BuildConfig string
	// Step is a short name for what the command was doing, such as git-clone or vite.
	Step string
	// Command is the command line.
	Command string
}

// Failure is a failed external command, with the context needed to diagnose it.
type Failure struct {
	Err error
	Command

	OutputTail string
	ExitCode   int
}

func (f *Failure) Error() string {
	msg := fmt.Sprintf("%s failed", f.Step)
	if f.BuildConfig != "" {
		msg += " for build config " + f.BuildConfig
	}
	msg += fmt.Sprintf(": %s: exit code %d", f.Command.Command, f.ExitCode)
	if f.Err != nil {
		msg += ": " + f.Err.Error()
	}
	return msg
}

func (f *Failure) Unwrap() error {
	return f.Err
}

// Check returns nil when res is a successful run. Otherwise it logs the failure at error level,
// with the build config, step, command, exit code and output tail as fields, and returns it as a
// *Failure.
func Check(cmd Command, res *easyexec.ExecResult) error {
	if res == nil {
		return logFailure(&Failure{Command: cmd, ExitCode: -1, Err: fmt.Errorf("no result")})
	}
	if res.Error == nil && res.ExitCode == 0 {
		return nil
	}
	return logFailure(&Failure{
		Command:    cmd,
		ExitCode:   res.ExitCode,
		OutputTail: Tail(res.Output, OutputTailLines),
		Err:        res.Error,
	})
}

func logFailure(f *Failure) error {
	log.WithFields(log.Fields{
		"buildConfig": f.BuildConfig,
		"step":        f.Step,
		"command":     f.Command.Command,
		"exitCode":    f.ExitCode,
		"output":      f.OutputTail,
	}).WithError(f.Err).Error("External command failed")
	return f
}

// CommandLine joins an executable and its arguments for display.
func CommandLine(executable string, args []string) string {
	return strings.Join(append([]string{executable}, args...), " ")
}

// Tail returns the last n lines of output, without trailing blank lines.
func Tail(output string, n int) string {
	lines := strings.Split(strings.TrimRight(output, "\r\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
