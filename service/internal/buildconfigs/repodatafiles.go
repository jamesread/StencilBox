package buildconfigs

import (
	"os"
	"path"
	"path/filepath"
	"strings"
)

// RepoDatafilePrefix marks a data file that is read from one of the build config's repos, eg
// "repo:my-data/links.yaml" reads links.yaml from the repo cloned as repos/my-data.
const RepoDatafilePrefix = "repo:"

// RepoStorageDir is where a build config's repos are cloned: "repos" in its directory.
func RepoStorageDir(cfg *BuildConfig) string {
	return filepath.Join(filepath.Dir(cfg.Path), "repos")
}

// DirName is the directory a repo is cloned into under RepoStorageDir. It follows git clone,
// which names the directory after the last part of the URL, without ".git".
func (r GitRepo) DirName() string {
	return strings.TrimSuffix(path.Base(strings.TrimRight(r.URL, "/")), ".git")
}

// ResolveDatafile returns the absolute path of a data file a build config names. Plain paths
// are relative to the build config's directory. "repo:<name>/<path>" paths are inside the repo
// cloned as repos/<name>, which must be one of the build config's repos, and may not leave it.
func ResolveDatafile(cfg *BuildConfig, datafile string) (string, error) {
	rest, isRepo := strings.CutPrefix(datafile, RepoDatafilePrefix)
	if !isRepo {
		return filepath.Join(filepath.Dir(cfg.Path), datafile), nil
	}

	name, rel, err := splitRepoDatafile(cfg, rest)
	if err != nil {
		return "", err
	}

	return resolveInsideRepo(filepath.Join(RepoStorageDir(cfg), name), rel)
}

func splitRepoDatafile(cfg *BuildConfig, rest string) (string, string, error) {
	name, rel, _ := strings.Cut(filepath.ToSlash(rest), "/")
	if !cfg.hasRepo(name) {
		return "", "", invalid("data file %q names repo %q, which is not in this build config's repos", RepoDatafilePrefix+rest, name)
	}

	rel = path.Clean(rel)
	if isEscapingPath(rel) {
		return "", "", invalid("data file %q must name a file inside repo %q", RepoDatafilePrefix+rest, name)
	}

	return name, rel, nil
}

func (cfg *BuildConfig) hasRepo(name string) bool {
	for _, repo := range cfg.Repos {
		if name != "" && repo.DirName() == name {
			return true
		}
	}
	return false
}

// resolveInsideRepo joins rel to the repo root, and refuses a file that a symlink takes out of
// the repo. Before the repo is first cloned the path cannot be checked, or read, so it is
// returned as it is.
func resolveInsideRepo(repoRoot, rel string) (string, error) {
	abs := filepath.Join(repoRoot, filepath.FromSlash(rel))
	if !pathExists(repoRoot) {
		return abs, nil
	}
	if !InsideDir(repoRoot, abs) {
		return "", invalid("data file %q is outside repo %q", rel, filepath.Base(repoRoot))
	}
	return abs, nil
}

func pathExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// DatafileRepo returns the name of the repo a data file comes from, or "" for a data file
// StencilBox owns. It covers "repo:" paths and plain paths into the repos clone directory.
func DatafileRepo(cfg *BuildConfig, datafile string) string {
	if rest, isRepo := strings.CutPrefix(datafile, RepoDatafilePrefix); isRepo {
		name, _, _ := strings.Cut(filepath.ToSlash(rest), "/")
		return name
	}

	rel, err := filepath.Rel(RepoStorageDir(cfg), filepath.Join(filepath.Dir(cfg.Path), datafile))
	if err != nil || !relIsInside(rel) {
		return ""
	}
	name, _, _ := strings.Cut(filepath.ToSlash(rel), "/")
	return name
}
