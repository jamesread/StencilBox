package cli

import (
	"fmt"
	"io"

	"github.com/jamesread/StencilBox/internal/generator"
)

const validateUsage = "[--config-dir DIR] [NAME...]"

// runValidate checks build configs without building them, printing one line per problem.
func runValidate(args []string, stdout, stderr io.Writer) int {
	common := &commonFlags{}
	fs := newFlagSet("validate", validateUsage, stderr, common)

	names, err := parseArgs(fs, args)
	if err != nil {
		return usageExitCode(err)
	}
	common.apply()

	configs, err := loadBuildConfigs(names)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "validate: %v\n", err)
		return ExitFailed
	}

	problems := 0
	for _, bc := range configs {
		problems += printProblems(stdout, generator.Validate(bc))
	}

	return summarise(stdout, len(configs), problems)
}

func printProblems(w io.Writer, problems []generator.Problem) int {
	for _, p := range problems {
		_, _ = fmt.Fprintln(w, p.String())
	}
	return len(problems)
}

func summarise(w io.Writer, configs, problems int) int {
	if problems > 0 {
		_, _ = fmt.Fprintf(w, "%d problem(s) found in %d build config(s)\n", problems, configs)
		return ExitFailed
	}

	_, _ = fmt.Fprintf(w, "%d build config(s) valid\n", configs)
	return ExitOK
}
