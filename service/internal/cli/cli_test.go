package cli

import (
	"bytes"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jamesread/StencilBox/internal/config"
)

// configDir creates a config directory holding the given files (paths relative to the
// directory) and points StencilBox at it for the rest of the test.
func configDir(t *testing.T, files map[string]string) string {
	t.Helper()

	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	t.Setenv("STENCILBOX_TEMPLATES_DIR", "")
	t.Cleanup(func() { config.SetConfigDir("") })

	return dir
}

// run runs a subcommand and returns its exit code and combined output.
func run(t *testing.T, args ...string) (int, string) {
	t.Helper()

	var out bytes.Buffer
	code, handled := Run(args, &out, &out)
	if !handled {
		t.Fatalf("Run(%v) was not handled", args)
	}

	return code, out.String()
}

const goodTemplate = `<h1>{{ .site.title }}</h1>{{ range .site.items }}<p>{{ . }}</p>{{ end }}`

func validConfig() map[string]string {
	return map[string]string{
		"buildconfigs/site.yaml":      "name: site\noutputdir: site\ntemplate: mytpl\ndatafiles:\n  site: data/site.yml\n",
		"buildconfigs/data/site.yml":  "title: Hello\nitems: [a, b]\n",
		"templates/mytpl/index.html":  goodTemplate,
		"templates/broken/index.html": `{{ index .site.items 5 }}`,
	}
}

func TestNoSubcommandIsNotHandled(t *testing.T) {
	for _, args := range [][]string{nil, {"-configdir", "/tmp"}, {"serve"}} {
		if _, handled := Run(args, &bytes.Buffer{}, &bytes.Buffer{}); handled {
			t.Errorf("Run(%v) handled, want the server to start", args)
		}
	}
}

func TestValidateValidConfig(t *testing.T) {
	dir := configDir(t, validConfig())

	code, out := run(t, "validate", "--config-dir", dir)
	if code != ExitOK {
		t.Fatalf("exit code %d, want 0; output:\n%s", code, out)
	}
	if !strings.Contains(out, "1 build config(s) valid") {
		t.Errorf("output %q does not report the config as valid", out)
	}
}

func TestValidateProblems(t *testing.T) {
	cases := []struct {
		name  string
		edit  map[string]string
		wants string
	}{
		{
			name:  "yaml syntax error",
			edit:  map[string]string{"buildconfigs/data/site.yml": "title: [unclosed\n"},
			wants: "site: data/site.yml: invalid YAML",
		},
		{
			name:  "missing data file",
			edit:  map[string]string{"buildconfigs/site.yaml": "name: site\noutputdir: site\ntemplate: mytpl\ndatafiles:\n  site: data/missing.yml\n"},
			wants: "site: data/missing.yml: data file not found",
		},
		{
			name:  "unknown template",
			edit:  map[string]string{"buildconfigs/site.yaml": "name: site\noutputdir: site\ntemplate: nosuch\ndatafiles:\n  site: data/site.yml\n"},
			wants: `site: site.yaml: template "nosuch" not found`,
		},
		{
			name:  "template execution error",
			edit:  map[string]string{"buildconfigs/site.yaml": "name: site\noutputdir: site\ntemplate: broken\ndatafiles:\n  site: data/site.yml\n"},
			wants: "template execution error",
		},
		{
			name:  "template parse error",
			edit:  map[string]string{"templates/mytpl/index.html": "{{ if }}"},
			wants: "template parse error",
		},
		{
			name:  "invalid build config",
			edit:  map[string]string{"buildconfigs/site.yaml": "name: site\nnosuchfield: true\n"},
			wants: "site: site.yaml: ",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			files := validConfig()
			maps.Copy(files, tc.edit)
			dir := configDir(t, files)

			code, out := run(t, "validate", "--config-dir", dir)
			if code == ExitOK {
				t.Fatalf("exit code 0, want non-zero; output:\n%s", out)
			}
			if !strings.Contains(out, tc.wants) {
				t.Errorf("output does not contain %q:\n%s", tc.wants, out)
			}
		})
	}
}

func TestValidateNamedConfig(t *testing.T) {
	files := validConfig()
	files["buildconfigs/other.yaml"] = "name: Other Site\noutputdir: other\ntemplate: nosuch\n"
	dir := configDir(t, files)

	// Flags after names, and selection by file name, both work.
	if code, out := run(t, "validate", "site", "--config-dir", dir); code != ExitOK {
		t.Fatalf("validate site: exit code %d; output:\n%s", code, out)
	}
	if code, out := run(t, "validate", "--config-dir", dir, "other"); code == ExitOK {
		t.Fatalf("validate other: exit code 0, want non-zero; output:\n%s", out)
	}
	if code, out := run(t, "validate", "--config-dir", dir, "missing"); code == ExitOK || !strings.Contains(out, `"missing" not found`) {
		t.Fatalf("validate missing: exit code %d; output:\n%s", code, out)
	}
}

func TestValidateNoBuildConfigs(t *testing.T) {
	dir := configDir(t, map[string]string{"buildconfigs/README": ""})

	if code, out := run(t, "validate", "--config-dir", dir); code == ExitOK {
		t.Fatalf("exit code 0 with no build configs; output:\n%s", out)
	}
}

func TestHelpExitsZero(t *testing.T) {
	if code, _ := run(t, "validate", "-h"); code != ExitOK {
		t.Errorf("validate -h: exit code %d, want 0", code)
	}
	if code, _ := run(t, "build", "--bogus"); code != ExitUsage {
		t.Errorf("build --bogus: exit code %d, want %d", code, ExitUsage)
	}
}

func TestBuildRequiresOnce(t *testing.T) {
	dir := configDir(t, validConfig())

	if code, _ := run(t, "build", "--config-dir", dir); code != ExitUsage {
		t.Errorf("exit code %d, want %d", code, ExitUsage)
	}
}

func TestBuildOnceFailingConfig(t *testing.T) {
	files := validConfig()
	files["buildconfigs/site.yaml"] = "name: site\noutputdir: site\ntemplate: nosuch\n"
	dir := configDir(t, files)

	code, out := run(t, "build", "--once", "--config-dir", dir, "--output-dir", t.TempDir())
	if code == ExitOK {
		t.Fatalf("exit code 0, want non-zero; output:\n%s", out)
	}
	if !strings.Contains(out, "FAIL site: ") {
		t.Errorf("output does not report the failure:\n%s", out)
	}
}

func TestBuildOnceSucceeds(t *testing.T) {
	if testing.Short() {
		t.Skip("runs vite")
	}
	if _, err := exec.LookPath("vite"); err != nil {
		t.Skip("vite is not installed")
	}

	dir := configDir(t, validConfig())
	outputDir := t.TempDir()

	code, out := run(t, "build", "--once", "--config-dir", dir, "--output-dir", outputDir)
	if code != ExitOK {
		t.Fatalf("exit code %d, want 0; output:\n%s", code, out)
	}
	if !strings.Contains(out, "ok   site: ") {
		t.Errorf("output does not report success:\n%s", out)
	}

	built, err := os.ReadFile(filepath.Join(outputDir, "site", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(built), "Hello") {
		t.Errorf("built page does not contain the data:\n%s", built)
	}
}
