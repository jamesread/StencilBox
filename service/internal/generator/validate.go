package generator

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/jamesread/StencilBox/internal/buildconfigs"
	"gopkg.in/yaml.v3"
)

// Problem is one thing wrong with a build config, as found by Validate.
type Problem struct {
	BuildConfig string
	File        string
	Message     string
}

func (p Problem) String() string {
	return p.BuildConfig + ": " + p.File + ": " + p.Message
}

// validation holds the state of one Validate call.
type validation struct {
	cfg      *buildconfigs.BuildConfig
	data     map[string]any
	problems []Problem
}

// Validate checks a build config without building it: each data file exists and is valid YAML,
// the template is found, and the template parses and executes against the data. It writes no
// output, fetches no favicons, clones no repositories and does not run vite.
func Validate(cfg *buildconfigs.BuildConfig) []Problem {
	v := &validation{cfg: cfg, data: make(map[string]any)}

	if cfg.ErrorMessage != "" {
		v.add(cfg.Filename, cfg.ErrorMessage)
		return v.problems
	}

	v.loadDatafiles()
	v.checkTemplate()

	return v.problems
}

func (v *validation) add(file, message string) {
	v.problems = append(v.problems, Problem{BuildConfig: v.cfg.Name, File: file, Message: message})
}

func (v *validation) loadDatafiles() {
	names := make([]string, 0, len(v.cfg.Datafiles))
	for name := range v.cfg.Datafiles {
		names = append(names, name)
	}
	slices.Sort(names)

	for _, name := range names {
		v.loadDatafile(name, v.cfg.Datafiles[name])
	}

	normalizeLinks(v.data)
}

func (v *validation) loadDatafile(name, relPath string) {
	data, err := parseDatafile(filepath.Join(filepath.Dir(v.cfg.Path), relPath))
	if err != nil {
		v.add(relPath, err.Error())
		return
	}

	if data != nil {
		v.data[name] = data
	}
}

// parseDatafile reads and parses a YAML data file, with errors worded for validate output.
func parseDatafile(path string) (any, error) {
	content, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, errors.New("data file not found")
	}
	if err != nil {
		return nil, err
	}

	var data any
	if err := yaml.Unmarshal(content, &data); err != nil {
		return nil, errors.New("invalid YAML: " + err.Error())
	}

	return data, nil
}

// normalizeLinks applies the same URL normalisation to links data as a build, without favicons.
func normalizeLinks(data map[string]any) {
	if links, ok := data["links"].(map[string]any); ok {
		normalizeLinksDataURLs(links)
	}
}

// checkTemplate finds and parses the template, then executes it if the data files were valid.
func (v *validation) checkTemplate() {
	templateDir, err := FindTemplate(v.cfg.Template)
	if err != nil {
		v.add(v.cfg.Filename, err.Error())
		return
	}

	indexPath := filepath.Join(templateDir.Path, "index.html")

	tmpl, err := parseTemplateFiles("", indexPath)
	if err != nil {
		v.add(indexPath, "template parse error: "+err.Error())
		return
	}

	if len(v.problems) > 0 {
		return
	}

	addTemplateGlobals(v.data, v.cfg, &map[string]string{})

	if err := tmpl.Execute(io.Discard, v.data); err != nil {
		v.add(indexPath, "template execution error: "+err.Error())
	}
}
