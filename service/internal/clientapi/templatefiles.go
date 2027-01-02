package clientapi

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"connectrpc.com/connect"
	pb "github.com/jamesread/StencilBox/gen/StencilBox/clientapi/v1"
	"github.com/jamesread/StencilBox/internal/buildconfigs"
	"github.com/jamesread/StencilBox/internal/generator"
	log "github.com/sirupsen/logrus"
	"gopkg.in/yaml.v3"
)

// maxTemplateFileSize bounds PutTemplateFile (and GetTemplateFile), as for data files.
const maxTemplateFileSize = maxDataFileSize

// maxTemplateFilePathLen bounds a template file path, so it stays well inside filesystem limits.
const maxTemplateFilePathLen = 255

// templateNamePattern is what PutTemplateFile accepts as a new (or existing) custom template name.
var templateNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

// templatePathSegmentPattern is one segment of a template file path, or a template name that
// can be read. It rules out "", ".", "..", hidden files, backslashes and absolute paths.
var templatePathSegmentPattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*$`)

func invalidTemplateArg(format string, args ...any) error {
	return connect.NewError(connect.CodeInvalidArgument, fmt.Errorf(format, args...))
}

// validateWritableTemplateName checks the name of a custom template PutTemplateFile may write.
func validateWritableTemplateName(name string) error {
	if !templateNamePattern.MatchString(name) {
		return invalidTemplateArg("template name %q must be lower case letters, digits and dashes, start with a letter or digit, and be at most 63 characters", name)
	}
	return nil
}

// validateReadableTemplateName checks a template name is one directory name, not a path.
func validateReadableTemplateName(name string) error {
	if !templatePathSegmentPattern.MatchString(name) {
		return invalidTemplateArg("template name %q is not valid", name)
	}
	return nil
}

// validateTemplateFilePath checks a path is relative to the template's directory and stays in
// it: no absolute paths, no "." or ".." segments, no hidden files and no backslashes.
func validateTemplateFilePath(rel string) error {
	if rel == "" || len(rel) > maxTemplateFilePathLen {
		return invalidTemplateArg("template file path must be given, and at most %d characters", maxTemplateFilePathLen)
	}
	for seg := range strings.SplitSeq(rel, "/") {
		if !templatePathSegmentPattern.MatchString(seg) {
			return invalidTemplateArg("template file path %q must be relative to the template, use letters, digits, dots, dashes and underscores, and not name hidden files", rel)
		}
	}
	return nil
}

// templateFileInside joins a template file path to the template's directory, and refuses it
// if, after resolving symlinks, it would be outside root (an existing directory).
func templateFileInside(root, templateDir, rel string) (string, error) {
	abs := filepath.Join(templateDir, filepath.FromSlash(rel))
	if !buildconfigs.InsideDir(root, abs) {
		return "", connect.NewError(connect.CodePermissionDenied, fmt.Errorf("template file %q is outside the template's directory", rel))
	}
	return abs, nil
}

// templateDirForRead finds a template the way builds do (custom before built-in), or a custom
// template that does not have an index.html yet.
func templateDirForRead(name string) (generator.TemplateDir, error) {
	if found, err := generator.FindTemplate(name); err == nil {
		return found, nil
	}
	custom := filepath.Join(generator.CustomTemplatesDir(), name)
	if info, err := os.Stat(custom); err == nil && info.IsDir() {
		return generator.TemplateDir{Path: custom, Source: generator.TemplateSourceCustom}, nil
	}
	return generator.TemplateDir{}, connect.NewError(connect.CodeNotFound, fmt.Errorf("template %s not found", name))
}

func (c *ClientApi) GetTemplateFile(ctx context.Context, req *connect.Request[pb.GetTemplateFileRequest]) (*connect.Response[pb.GetTemplateFileResponse], error) {
	name, rel := req.Msg.GetTemplateName(), req.Msg.GetFilePath()
	if err := firstConnectErr(validateReadableTemplateName(name), validateTemplateFilePath(rel)); err != nil {
		return nil, err
	}
	dir, err := templateDirForRead(name)
	if err != nil {
		return nil, err
	}
	abs, err := templateFileInside(dir.Path, dir.Path, rel)
	if err != nil {
		return nil, err
	}
	content, err := readTemplateFile(abs, rel)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.GetTemplateFileResponse{
		TemplateName: name,
		FilePath:     rel,
		Content:      string(content),
		Sha256:       sha256Hex(content),
		Source:       dir.Source,
	}), nil
}

// firstConnectErr returns the first non-nil error.
func firstConnectErr(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

// readTemplateFile reads a regular file of at most maxTemplateFileSize bytes.
func readTemplateFile(abs, rel string) ([]byte, error) {
	if err := checkReadableTemplateFile(abs, rel); err != nil {
		return nil, err
	}
	content, err := os.ReadFile(abs)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, errors.New("failed to read template file"))
	}
	return content, nil
}

func checkReadableTemplateFile(abs, rel string) error {
	info, err := os.Stat(abs)
	if errors.Is(err, os.ErrNotExist) {
		return connect.NewError(connect.CodeNotFound, fmt.Errorf("template file %s not found", rel))
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxTemplateFileSize {
		return invalidTemplateArg("template file %s is not a regular file of at most %d bytes", rel, maxTemplateFileSize)
	}
	return nil
}

func (c *ClientApi) PutTemplateFile(ctx context.Context, req *connect.Request[pb.PutTemplateFileRequest]) (*connect.Response[pb.PutTemplateFileResponse], error) {
	content, err := parseTemplateFileRequest(req.Msg)
	if err != nil {
		return nil, err
	}

	c.dataFilesMu.Lock()
	defer c.dataFilesMu.Unlock()

	name := req.Msg.GetTemplateName()
	abs, err := c.storeTemplateFile(ctx, req.Msg, content)
	if err != nil {
		return nil, err
	}
	log.WithFields(log.Fields{"template": name, "path": abs, "user": actorName(ctx), "bytes": len(content)}).Info("Template file updated")

	c.templates = readTemplates()
	return connect.NewResponse(&pb.PutTemplateFileResponse{
		TemplateName:           name,
		FilePath:               req.Msg.GetFilePath(),
		Sha256:                 sha256Hex(content),
		RebuildingBuildConfigs: c.rebuildTemplateUsers(name),
	}), nil
}

// storeTemplateFile checks the caller may change the template and the file has not changed
// since it was read, then writes it. It returns the file's absolute path. Call it with
// dataFilesMu held.
func (c *ClientApi) storeTemplateFile(ctx context.Context, msg *pb.PutTemplateFileRequest, content []byte) (string, error) {
	if err := c.checkTemplateScope(ctx, msg.GetTemplateName()); err != nil {
		return "", err
	}
	abs, err := customTemplateFilePath(msg.GetTemplateName(), msg.GetFilePath())
	if err != nil {
		return "", err
	}
	if err = checkExpectedSHA(abs, msg.GetExpectedSha256()); err != nil {
		return "", err
	}
	return abs, writeTemplateFile(abs, content)
}

// parseTemplateFileRequest validates the name, path and content of a PutTemplateFile request.
func parseTemplateFileRequest(msg *pb.PutTemplateFileRequest) ([]byte, error) {
	if err := firstConnectErr(validateWritableTemplateName(msg.GetTemplateName()), validateTemplateFilePath(msg.GetFilePath())); err != nil {
		return nil, err
	}
	content := []byte(msg.GetContent())
	if len(content) > maxTemplateFileSize {
		return nil, invalidTemplateArg("template file is larger than %d bytes", maxTemplateFileSize)
	}
	return content, validateTemplateMetadata(msg.GetFilePath(), content)
}

// validateTemplateMetadata refuses a metadata.yaml that would break the template.
func validateTemplateMetadata(rel string, content []byte) error {
	if rel != "metadata.yaml" {
		return nil
	}
	var md TemplateMetadata
	if err := yaml.Unmarshal(content, &md); err != nil {
		return invalidTemplateArg("metadata.yaml is not valid: %v", err)
	}
	return nil
}

// checkTemplateScope refuses a template change for an API key that cannot use every build
// config the change would rebuild. A template names no build config, so without this a key
// limited to one site could change any other site through its template.
func (c *ClientApi) checkTemplateScope(ctx context.Context, name string) error {
	for _, bc := range c.configsUsingTemplate(name) {
		if !buildConfigAllowed(ctx, bc) {
			return errScope("this API key cannot change template %q, because build config %q uses it", name, bc)
		}
	}
	return nil
}

// customTemplateFilePath resolves a file of a custom template, creating the custom templates
// directory if it does not exist yet.
func customTemplateFilePath(name, rel string) (string, error) {
	root := generator.CustomTemplatesDir()
	if strings.TrimSpace(root) == "" {
		return "", connect.NewError(connect.CodeFailedPrecondition, errors.New("there is no custom templates directory to write to"))
	}
	if err := os.MkdirAll(root, 0o750); err != nil {
		log.WithError(err).WithField("path", root).Error("Creating the custom templates directory")
		return "", connect.NewError(connect.CodeFailedPrecondition, errors.New("the custom templates directory cannot be created"))
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return "", connect.NewError(connect.CodeInternal, errors.New("failed to resolve the custom templates directory"))
	}
	// The template's directory may not exist yet, so the file is checked against the root.
	return templateFileInside(root, filepath.Join(root, name), rel)
}

// writeTemplateFile creates the file's directories and replaces the file in one step.
func writeTemplateFile(abs string, content []byte) error {
	if err := os.MkdirAll(filepath.Dir(abs), 0o750); err != nil {
		log.WithError(err).WithField("path", abs).Error("Creating template directory")
		return connect.NewError(connect.CodeInternal, errors.New("failed to create the template directory"))
	}
	if err := buildconfigs.WriteFileAtomic(abs, content); err != nil {
		log.WithError(err).WithField("path", abs).Error("Writing template file")
		return connect.NewError(connect.CodeInternal, errors.New("failed to write template file"))
	}
	return nil
}

// rebuildTemplateUsers rebuilds every build config that uses the template, as a data file
// change would.
func (c *ClientApi) rebuildTemplateUsers(name string) []string {
	names := c.configsUsingTemplate(name)
	for _, bc := range names {
		c.autoRebuild(bc)
	}
	return names
}

// configsUsingTemplate returns the sorted names of the build configs that use the template.
func (c *ClientApi) configsUsingTemplate(name string) []string {
	names := []string{}
	for bcName, bc := range c.buildConfigs {
		if bc.Template == name {
			names = append(names, bcName)
		}
	}
	sort.Strings(names)
	return names
}
