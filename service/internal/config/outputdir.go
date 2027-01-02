package config

import (
	"os"
	"strings"

	"github.com/jamesread/golure/pkg/dirs"
	log "github.com/sirupsen/logrus"
)

// FindOutputDir returns the directory built sites are written to: STENCILBOX_OUTPUT_DIR, else
// the first existing well-known output directory, else a default.
func FindOutputDir() string {
	if dir := strings.TrimSpace(os.Getenv("STENCILBOX_OUTPUT_DIR")); dir != "" {
		return dir
	}

	outputdir, err := dirs.GetFirstExistingDirectory("output", []string{
		"/config/output/",
		"/var/www/StencilBox/",
		"../sb-output/",
	})

	if err != nil {
		def := defaultOutputDir()
		log.Warnf("Did not find the output directory, using default %s", def)
		return def
	}

	return outputdir
}

func defaultOutputDir() string {
	if _, err := os.Stat("/config"); err == nil {
		return "/config/output"
	}
	return "./sb-output"
}
