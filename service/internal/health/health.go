// Package health holds StencilBox's background health checks, run by armature-health
// (github.com/jamesread/armature-health) and shown on the System page.
package health

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"sort"
	"strings"

	"github.com/jamesread/StencilBox/internal/buildconfigs"
	armhealth "github.com/jamesread/armature-health/v2"
	"github.com/jamesread/armature-health/v2/checks"
	"github.com/jamesread/armature-health/v2/errorlog"
	"github.com/jamesread/armature-health/v2/store"
	"github.com/jamesread/armature-health/v2/store/sqlstore"
)

// Deps is what the checks need from the rest of StencilBox.
type Deps struct {
	// DB holds the health tables; nil keeps issues in memory (no database).
	DB *sql.DB
	// UsesDefaultAdminPassword reports whether "admin" still has the password "admin"; nil
	// without a database.
	UsesDefaultAdminPassword func(ctx context.Context) (bool, error)
	// BuildConfigs returns the build configs currently loaded.
	BuildConfigs func() map[string]*buildconfigs.BuildConfig
	ErrorLog     *errorlog.ErrorLog
	Getenv       func(string) string
	// OutputDir is where built sites are written.
	OutputDir string
}

// NewService returns the health service with StencilBox's checks. Run it with
// RunPeriodically. Notifications are not sent: issues are shown on the System page.
func NewService(deps Deps) *armhealth.Service {
	var st store.Store // nil: armature-health keeps issues in memory
	if deps.DB != nil {
		st = sqlstore.New(deps.DB, "sqlite")
	}
	return armhealth.NewService(st, DefaultChecks(deps), nil, armhealth.Options{})
}

// DefaultChecks returns every StencilBox check that deps can support.
func DefaultChecks(deps Deps) []armhealth.Check {
	getenv := deps.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}

	list := []armhealth.Check{
		checks.RiskySettings{Getenv: getenv, EnvVars: riskyEnvVars},
		BuildConfigErrorsCheck{BuildConfigs: deps.BuildConfigs},
		OutputDirWritableCheck{Dir: deps.OutputDir},
		BuildURLBaseCheck{Getenv: getenv},
	}
	if deps.UsesDefaultAdminPassword != nil {
		list = append(list, checks.DefaultPassword{
			Product:             "StencilBox",
			Link:                "/control-panel/iam/users",
			UsesDefaultPassword: deps.UsesDefaultAdminPassword,
		})
	} else {
		list = append(list, NoDatabaseCheck{})
	}
	if deps.ErrorLog != nil {
		list = append(list, errorlog.RecentErrorsCheck{Log: deps.ErrorLog})
	}
	return list
}

var riskyEnvVars = []checks.RiskyEnvVar{
	{
		Name:     "STENCILBOX_DEV_DISABLE_AUTH",
		Severity: armhealth.SeverityError,
		Detail:   "Every request runs as an anonymous superuser. Only use this for development; unset it in production.",
	},
}

// BuildConfigErrorsCheck reports build configs that failed to load.
type BuildConfigErrorsCheck struct {
	BuildConfigs func() map[string]*buildconfigs.BuildConfig
}

func (c BuildConfigErrorsCheck) ID() string    { return "buildconfigs.errors" }
func (c BuildConfigErrorsCheck) Title() string { return "Build configs that failed to load" }

func (c BuildConfigErrorsCheck) Run(ctx context.Context) ([]armhealth.Issue, error) {
	if c.BuildConfigs == nil {
		return nil, nil
	}
	configs := c.BuildConfigs()
	names := brokenBuildConfigNames(configs)
	issues := make([]armhealth.Issue, 0, len(names))
	for _, name := range names {
		issues = append(issues, buildConfigIssue(name, configs[name]))
	}
	return issues, nil
}

// brokenBuildConfigNames returns the sorted names of configs that failed to load.
func brokenBuildConfigNames(configs map[string]*buildconfigs.BuildConfig) []string {
	names := make([]string, 0, len(configs))
	for name, cfg := range configs {
		if cfg != nil && cfg.ErrorMessage != "" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

func buildConfigIssue(name string, cfg *buildconfigs.BuildConfig) armhealth.Issue {
	return armhealth.Issue{
		Key:      "buildconfig:" + name,
		Severity: armhealth.SeverityWarning,
		Title:    fmt.Sprintf("Build config %q has an error", name),
		Detail:   fmt.Sprintf("%s (%s). It cannot be built until this is fixed.", cfg.ErrorMessage, cfg.Path),
		Link:     "/build-config/" + url.PathEscape(name),
	}
}

// OutputDirWritableCheck reports when built sites cannot be written.
type OutputDirWritableCheck struct {
	Dir string
}

func (c OutputDirWritableCheck) ID() string    { return "output.writable" }
func (c OutputDirWritableCheck) Title() string { return "Output directory is writable" }

func (c OutputDirWritableCheck) Run(ctx context.Context) ([]armhealth.Issue, error) {
	if c.Dir == "" {
		return nil, nil
	}
	if err := checkWritable(c.Dir); err != nil {
		return []armhealth.Issue{{
			Key:      "output-dir",
			Severity: armhealth.SeverityError,
			Title:    "Cannot write to the output directory",
			Detail:   fmt.Sprintf("Builds write their sites to %s, but: %v. Fix the directory permissions, or set STENCILBOX_OUTPUT_DIR.", c.Dir, err),
			Link:     "/system",
		}}, nil
	}
	return nil, nil
}

func checkWritable(dir string) error {
	info, err := os.Stat(dir)
	if errors.Is(err, os.ErrNotExist) {
		// Builds create it; it only matters that the parent is writable.
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("it is not a directory")
	}
	f, err := os.CreateTemp(dir, ".stencilbox-health-*")
	if err != nil {
		return err
	}
	name := f.Name()
	_ = f.Close()
	return os.Remove(name)
}

// BuildURLBaseCheck reports a STENCILBOX_BUILD_URL_BASE that is not an absolute URL.
type BuildURLBaseCheck struct {
	Getenv func(string) string
}

func (c BuildURLBaseCheck) ID() string    { return "config.build_url_base" }
func (c BuildURLBaseCheck) Title() string { return "External URL base for built pages" }

func (c BuildURLBaseCheck) Run(ctx context.Context) ([]armhealth.Issue, error) {
	raw := strings.TrimSpace(c.Getenv("STENCILBOX_BUILD_URL_BASE"))
	if raw == "" || isAbsoluteHTTPURL(raw) {
		return nil, nil
	}
	return []armhealth.Issue{{
		Key:      "invalid",
		Severity: armhealth.SeverityWarning,
		Title:    "STENCILBOX_BUILD_URL_BASE is not an absolute URL",
		Detail:   fmt.Sprintf("%q should look like https://sites.example.com, so links to built pages work.", raw),
		Link:     "/system",
	}}, nil
}

func isAbsoluteHTTPURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return false
	}
	return u.Scheme == "http" || u.Scheme == "https"
}

// NoDatabaseCheck notes that StencilBox runs without a database (localhost only).
type NoDatabaseCheck struct{}

func (NoDatabaseCheck) ID() string    { return "database.disabled" }
func (NoDatabaseCheck) Title() string { return "Database" }

func (NoDatabaseCheck) Run(ctx context.Context) ([]armhealth.Issue, error) {
	return []armhealth.Issue{{
		Key:      "disabled",
		Severity: armhealth.SeverityInfo,
		Title:    "StencilBox is running without a database",
		Detail:   "Only requests from localhost are accepted, and user accounts, IAM, API keys and stored health issues are unavailable.",
	}}, nil
}
