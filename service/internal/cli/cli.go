// Package cli implements the StencilBox subcommands (build, validate) that run once and exit,
// for CI pipelines and pre-commit hooks. Without a subcommand StencilBox starts its server.
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/jamesread/StencilBox/internal/buildconfigs"
	"github.com/jamesread/StencilBox/internal/config"
	log "github.com/sirupsen/logrus"
)

// Exit codes returned by Run.
const (
	ExitOK      = 0
	ExitFailed  = 1
	ExitUsage   = 2
	commandName = "StencilBox"
)

type command func(args []string, stdout, stderr io.Writer) int

var commands = map[string]command{
	"build":    runBuild,
	"validate": runValidate,
}

// Run runs the subcommand named by args[0] and returns its exit code. handled is false when
// args does not start with a subcommand, in which case the caller should start the server.
func Run(args []string, stdout, stderr io.Writer) (code int, handled bool) {
	if len(args) == 0 {
		return ExitOK, false
	}

	cmd, ok := commands[args[0]]
	if !ok {
		return ExitOK, false
	}

	setupLogging(stderr)

	return cmd(args[1:], stdout, stderr), true
}

// setupLogging keeps subcommand output to results and problems: server progress logs are only
// shown with STENCILBOX_DEBUG set.
func setupLogging(stderr io.Writer) {
	log.SetOutput(stderr)

	if os.Getenv("STENCILBOX_DEBUG") != "" {
		log.SetLevel(log.DebugLevel)
		return
	}

	log.SetLevel(log.WarnLevel)
}

// commonFlags are the flags every subcommand accepts.
type commonFlags struct {
	configDir string
}

func newFlagSet(name, usage string, stderr io.Writer, common *commonFlags) *flag.FlagSet {
	fs := flag.NewFlagSet(commandName+" "+name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		_, _ = fmt.Fprintf(stderr, "Usage: %s %s %s\n\n", commandName, name, usage)
		fs.PrintDefaults()
	}

	fs.StringVar(&common.configDir, "config-dir", "", "directory containing config.yaml and buildconfigs/ (default: search the usual locations)")
	fs.StringVar(&common.configDir, "configdir", "", "alias for --config-dir")

	return fs
}

// parseArgs parses flags and returns the positional arguments. Flags may come before or after
// positional arguments.
func parseArgs(fs *flag.FlagSet, args []string) ([]string, error) {
	var positional []string

	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}

		args = fs.Args()
		if len(args) == 0 {
			return positional, nil
		}

		positional = append(positional, args[0])
		args = args[1:]
	}
}

// usageExitCode is the exit code for a flag parsing error: 0 for -h, otherwise ExitUsage.
func usageExitCode(err error) int {
	if errors.Is(err, flag.ErrHelp) {
		return ExitOK
	}
	return ExitUsage
}

func (c *commonFlags) apply() {
	if c.configDir != "" {
		config.SetConfigDir(c.configDir)
	}
}

// loadBuildConfigs reads the build configs and selects the named ones, or all of them (sorted by
// name) when names is empty.
func loadBuildConfigs(names []string) ([]*buildconfigs.BuildConfig, error) {
	dir, err := buildconfigs.GetConfigDir()
	if err != nil {
		return nil, fmt.Errorf("no build configs directory found: %w", err)
	}

	all := buildconfigs.ReadConfigFiles()
	if len(all) == 0 {
		return nil, fmt.Errorf("no build configs found in %s", dir)
	}

	if len(names) == 0 {
		return sortedConfigs(all), nil
	}

	return selectConfigs(all, names)
}

func sortedConfigs(all map[string]*buildconfigs.BuildConfig) []*buildconfigs.BuildConfig {
	ret := make([]*buildconfigs.BuildConfig, 0, len(all))
	for _, bc := range all {
		ret = append(ret, bc)
	}

	slices.SortFunc(ret, func(a, b *buildconfigs.BuildConfig) int {
		return strings.Compare(a.Name, b.Name)
	})

	return ret
}

func selectConfigs(all map[string]*buildconfigs.BuildConfig, names []string) ([]*buildconfigs.BuildConfig, error) {
	ret := make([]*buildconfigs.BuildConfig, 0, len(names))

	for _, name := range names {
		bc := findConfig(all, name)
		if bc == nil {
			return nil, fmt.Errorf("build config %q not found", name)
		}
		ret = append(ret, bc)
	}

	return ret, nil
}

// findConfig finds a build config by its name, or by its file name with or without .yaml.
func findConfig(all map[string]*buildconfigs.BuildConfig, name string) *buildconfigs.BuildConfig {
	if bc, ok := all[name]; ok {
		return bc
	}

	for _, bc := range all {
		if bc.Filename == name || strings.TrimSuffix(bc.Filename, ".yaml") == name {
			return bc
		}
	}

	return nil
}
