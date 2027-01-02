package cli

import (
	"context"
	"fmt"
	"io"
	"path/filepath"

	"github.com/jamesread/StencilBox/internal/buildconfigs"
	"github.com/jamesread/StencilBox/internal/config"
	"github.com/jamesread/StencilBox/internal/generator"
	log "github.com/sirupsen/logrus"
)

const buildUsage = "--once [--config-dir DIR] [--output-dir DIR] [NAME...]"

type buildFlags struct {
	commonFlags
	outputDir string
	once      bool
}

// runBuild builds build configs one after another, printing one result line per config.
func runBuild(args []string, stdout, stderr io.Writer) int {
	flags := &buildFlags{}
	fs := newFlagSet("build", buildUsage, stderr, &flags.commonFlags)
	fs.BoolVar(&flags.once, "once", false, "build, print the results and exit (required)")
	fs.StringVar(&flags.outputDir, "output-dir", "", "directory to write built sites to (default: STENCILBOX_OUTPUT_DIR or the usual locations)")

	names, err := parseArgs(fs, args)
	if err != nil {
		return usageExitCode(err)
	}

	if !flags.once {
		_, _ = fmt.Fprintln(stderr, "build: --once is required (to build continuously, run StencilBox without a subcommand)")
		fs.Usage()
		return ExitUsage
	}

	flags.apply()

	return buildAll(names, resolveOutputDir(flags.outputDir), stdout, stderr)
}

func resolveOutputDir(flagValue string) string {
	dir := flagValue
	if dir == "" {
		dir = config.FindOutputDir()
	}

	if abs, err := filepath.Abs(dir); err == nil {
		return abs
	}
	return dir
}

func buildAll(names []string, outputDir string, stdout, stderr io.Writer) int {
	configs, err := loadBuildConfigs(names)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "build: %v\n", err)
		return ExitFailed
	}

	failed := 0
	for _, bc := range configs {
		failed += reportBuild(stdout, bc, outputDir, buildOne(outputDir, bc))
	}

	if failed > 0 {
		_, _ = fmt.Fprintf(stdout, "%d of %d build(s) failed\n", failed, len(configs))
		return ExitFailed
	}

	return ExitOK
}

// buildOne runs a build synchronously. Progress updates are logged at debug level.
func buildOne(outputDir string, bc *buildconfigs.BuildConfig) *generator.BuildStatus {
	status := &generator.BuildStatus{}

	if bc.ErrorMessage != "" {
		status.IsError = true
		status.Message = "invalid build config: " + bc.ErrorMessage
		return status
	}

	updates := make(chan string)
	go generator.Generate(context.Background(), outputDir, bc, status, updates)

	for update := range updates {
		log.WithField("buildconfig", bc.Name).Debug(update)
	}

	return status
}

// reportBuild prints the result line for a build and returns 1 if it failed, else 0.
func reportBuild(w io.Writer, bc *buildconfigs.BuildConfig, outputDir string, status *generator.BuildStatus) int {
	if status.IsError {
		_, _ = fmt.Fprintf(w, "FAIL %s: %s\n", bc.Name, status.Message)
		return 1
	}

	_, _ = fmt.Fprintf(w, "ok   %s: %s (%s)\n", bc.Name, filepath.Join(outputDir, bc.OutputDir), status.OutputSizeHumanReadable)
	return 0
}
