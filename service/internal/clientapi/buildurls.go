package clientapi

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/jamesread/StencilBox/internal/generator"
)

// externalBuildURL is the fully external URL of a build config's built page:
// STENCILBOX_BUILD_URL_BASE + "/" + outputDir. It is empty when the base is not set, so the web
// UI falls back to its own address, or when the config has no output directory.
func externalBuildURL(outputDir string) string {
	base := strings.TrimRight(generator.BuildUrlBase(), "/")
	rel := strings.Trim(filepath.ToSlash(outputDir), "/")
	if base == "" || rel == "" {
		return ""
	}
	return base + "/" + rel
}

// hasBuild reports whether outputDir (relative to baseOutputDir) holds a build.
func hasBuild(baseOutputDir, outputDir string) bool {
	rel := strings.Trim(filepath.ToSlash(outputDir), "/")
	if baseOutputDir == "" || rel == "" {
		return false
	}
	dir := filepath.Join(baseOutputDir, filepath.FromSlash(rel))
	if !isInsideDir(baseOutputDir, dir) {
		return false
	}
	entries, err := os.ReadDir(dir)
	return err == nil && len(entries) > 0
}

func isInsideDir(base, path string) bool {
	rel, err := filepath.Rel(base, path)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
