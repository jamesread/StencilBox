package clientapi

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"connectrpc.com/connect"
	pb "github.com/jamesread/StencilBox/gen/StencilBox/clientapi/v1"
	clientapiconnect "github.com/jamesread/StencilBox/gen/StencilBox/clientapi/v1/clientapi_pbconnect"
	"github.com/jamesread/StencilBox/internal/buildconfigs"
	"github.com/jamesread/StencilBox/internal/iam"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type templateFileFixture struct {
	admin     clientapiconnect.StencilBoxApiServiceClient
	newClient func() clientapiconnect.StencilBoxApiServiceClient
	custom    string // custom templates directory (does not exist until the first write)
	outside   string // a directory outside every template directory
}

// newTemplateFileFixture sets up a built-in template "builtin-one" (found through
// ../templates, as in a source checkout), an empty custom templates directory, and build
// configs "site" (template my-tpl) and "other" (template builtin-one).
func newTemplateFileFixture(t *testing.T) templateFileFixture {
	t.Helper()
	newClient, api := newIamTestClient(t)
	ctx := context.Background()

	root := t.TempDir()
	builtin := filepath.Join(root, "templates", "builtin-one")
	require.NoError(t, os.MkdirAll(builtin, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(builtin, "index.html"), []byte("<html>builtin</html>"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(builtin, "metadata.yaml"), []byte("description: The built-in one\n"), 0o600))
	work := filepath.Join(root, "work")
	require.NoError(t, os.MkdirAll(work, 0o750))
	t.Chdir(work)

	custom := filepath.Join(root, "config", "templates")
	t.Setenv("STENCILBOX_TEMPLATES_DIR", custom)
	outside := filepath.Join(root, "outside")
	require.NoError(t, os.MkdirAll(outside, 0o750))

	api.buildCtx, api.buildCancel = context.WithCancel(ctx)
	api.BaseOutputDir = t.TempDir()
	api.historyPath = filepath.Join(t.TempDir(), "history.json")
	api.buildHistory = map[string][]*pb.BuildHistoryEntry{}
	api.buildConfigs = map[string]*buildconfigs.BuildConfig{
		"site":  {Name: "site", Template: "my-tpl", OutputDir: "site", Path: filepath.Join(root, "site.yaml")},
		"other": {Name: "other", Template: "builtin-one", OutputDir: "other", Path: filepath.Join(root, "other.yaml")},
	}
	api.templates = readTemplates()
	t.Cleanup(func() { api.buildCancel(); api.builds.Wait() })

	admin := newClient()
	require.True(t, login(t, admin, iam.DefaultAdminUsername, iam.DefaultAdminPassword))
	return templateFileFixture{admin: admin, newClient: newClient, custom: custom, outside: outside}
}

func (f templateFileFixture) put(c clientapiconnect.StencilBoxApiServiceClient, key string, m *pb.PutTemplateFileRequest) (*pb.PutTemplateFileResponse, error) {
	r := connect.NewRequest(m)
	if key != "" {
		r.Header().Set("Authorization", "Bearer "+key)
	}
	res, err := c.PutTemplateFile(context.Background(), r)
	if err != nil {
		return nil, err
	}
	return res.Msg, nil
}

func (f templateFileFixture) get(name, rel string) (*pb.GetTemplateFileResponse, error) {
	res, err := f.admin.GetTemplateFile(context.Background(), connect.NewRequest(&pb.GetTemplateFileRequest{TemplateName: name, FilePath: rel}))
	if err != nil {
		return nil, err
	}
	return res.Msg, nil
}

func TestTemplateFilesListAndReadBuiltin(t *testing.T) {
	f := newTemplateFileFixture(t)

	list, err := f.admin.GetTemplates(context.Background(), connect.NewRequest(&pb.GetTemplatesRequest{}))
	require.NoError(t, err)
	require.Len(t, list.Msg.GetTemplates(), 1)
	assert.Equal(t, "builtin-one", list.Msg.GetTemplates()[0].GetName())
	assert.Equal(t, "built-in", list.Msg.GetTemplates()[0].GetSource())
	assert.Equal(t, "The built-in one", list.Msg.GetTemplates()[0].GetDescription())

	got, err := f.get("builtin-one", "index.html")
	require.NoError(t, err)
	assert.Equal(t, "<html>builtin</html>", got.GetContent())
	assert.Equal(t, "built-in", got.GetSource())
	assert.Equal(t, sha256Hex([]byte("<html>builtin</html>")), got.GetSha256())

	_, err = f.get("builtin-one", "missing.html")
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
	_, err = f.get("no-such-template", "index.html")
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
	_, err = f.get("builtin-one", "../builtin-one/index.html")
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	_, err = f.get("..", "templates/builtin-one/index.html")
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}

func TestPutTemplateFileRejectsBadNamesAndPaths(t *testing.T) {
	f := newTemplateFileFixture(t)

	for _, name := range []string{"", "Bad", "-lead", "a/b", "..", ".hidden", "a_b", strings.Repeat("a", 64)} {
		_, err := f.put(f.admin, "", &pb.PutTemplateFileRequest{TemplateName: name, FilePath: "index.html", Content: "x"})
		assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err), "name %q", name)
	}
	for _, rel := range []string{"", "/etc/passwd", "../escape.html", "a/../../escape.html", "./index.html", "a//b",
		".hidden", "dir/.git/config", `a\b`, "index.html/", strings.Repeat("a", 256)} {
		_, err := f.put(f.admin, "", &pb.PutTemplateFileRequest{TemplateName: "my-tpl", FilePath: rel, Content: "x"})
		assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err), "path %q", rel)
	}
	_, err := os.Stat(f.custom)
	assert.True(t, os.IsNotExist(err), "nothing was written")

	_, err = f.put(f.admin, "", &pb.PutTemplateFileRequest{TemplateName: "my-tpl", FilePath: "metadata.yaml", Content: "layers: [unclosed"})
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err), "metadata.yaml must be valid YAML")
	_, err = f.put(f.admin, "", &pb.PutTemplateFileRequest{TemplateName: "my-tpl", FilePath: "index.html", Content: strings.Repeat("x", maxTemplateFileSize+1)})
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err), "size cap")
}

func TestPutTemplateFileRefusesSymlinkEscape(t *testing.T) {
	f := newTemplateFileFixture(t)

	tplDir := filepath.Join(f.custom, "my-tpl")
	require.NoError(t, os.MkdirAll(tplDir, 0o750))
	require.NoError(t, os.Symlink(f.outside, filepath.Join(tplDir, "link")))
	secret := filepath.Join(f.outside, "secret.txt")
	require.NoError(t, os.WriteFile(secret, []byte("secret"), 0o600))
	require.NoError(t, os.Symlink(secret, filepath.Join(tplDir, "secret.txt")))
	require.NoError(t, os.Symlink(f.outside, filepath.Join(f.custom, "linked-tpl")))

	_, err := f.put(f.admin, "", &pb.PutTemplateFileRequest{TemplateName: "my-tpl", FilePath: "link/evil.html", Content: "x"})
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
	_, err = f.put(f.admin, "", &pb.PutTemplateFileRequest{TemplateName: "linked-tpl", FilePath: "index.html", Content: "x"})
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err), "a template directory that links outside")
	_, err = os.Stat(filepath.Join(f.outside, "evil.html"))
	assert.True(t, os.IsNotExist(err))
	_, err = os.Stat(filepath.Join(f.outside, "index.html"))
	assert.True(t, os.IsNotExist(err))

	_, err = f.get("my-tpl", "secret.txt")
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err), "reads do not follow symlinks out either")
}

func TestPutTemplateFileWritesAndRebuilds(t *testing.T) {
	f := newTemplateFileFixture(t)

	res, err := f.put(f.admin, "", &pb.PutTemplateFileRequest{TemplateName: "my-tpl", FilePath: "index.html", Content: "<html>v1</html>"})
	require.NoError(t, err)
	assert.Equal(t, []string{"site"}, res.GetRebuildingBuildConfigs(), "build configs using the template are rebuilt")
	onDisk, err := os.ReadFile(filepath.Join(f.custom, "my-tpl", "index.html"))
	require.NoError(t, err)
	assert.Equal(t, "<html>v1</html>", string(onDisk))

	got, err := f.get("my-tpl", "index.html")
	require.NoError(t, err)
	assert.Equal(t, "custom", got.GetSource())
	assert.Equal(t, res.GetSha256(), got.GetSha256())

	_, err = f.put(f.admin, "", &pb.PutTemplateFileRequest{TemplateName: "my-tpl", FilePath: "index.html", Content: "<html>v2</html>", ExpectedSha256: "stale"})
	assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err), "a stale hash is refused")
	_, err = f.put(f.admin, "", &pb.PutTemplateFileRequest{TemplateName: "my-tpl", FilePath: "index.html", Content: "<html>v2</html>", ExpectedSha256: got.GetSha256()})
	require.NoError(t, err)

	_, err = f.put(f.admin, "", &pb.PutTemplateFileRequest{TemplateName: "my-tpl", FilePath: "partials/nav.html", Content: "nav"})
	require.NoError(t, err, "subdirectories are created")

	list, err := f.admin.GetTemplates(context.Background(), connect.NewRequest(&pb.GetTemplatesRequest{}))
	require.NoError(t, err)
	assert.Len(t, list.Msg.GetTemplates(), 2, "the new template is listed")

	// A custom template shadows the built-in one of the same name, as on disk.
	res, err = f.put(f.admin, "", &pb.PutTemplateFileRequest{TemplateName: "builtin-one", FilePath: "index.html", Content: "<html>mine</html>"})
	require.NoError(t, err)
	assert.Equal(t, []string{"other"}, res.GetRebuildingBuildConfigs())
	got, err = f.get("builtin-one", "index.html")
	require.NoError(t, err)
	assert.Equal(t, "custom", got.GetSource())
	assert.Equal(t, "<html>mine</html>", got.GetContent())
}

func TestTemplateFilePermissions(t *testing.T) {
	f := newTemplateFileFixture(t)
	ctx := context.Background()

	newKey := func(scope *pb.ApiKeyScope) string {
		created, err := f.admin.CreateApiKey(ctx, connect.NewRequest(&pb.CreateApiKeyRequest{Name: "k", Scope: scope}))
		require.NoError(t, err)
		return created.Msg.GetKey()
	}
	c := f.newClient()

	viewOnly := newKey(&pb.ApiKeyScope{RestrictPermissions: true, Permissions: []string{"buildconfigs.view"}})
	_, err := f.put(c, viewOnly, &pb.PutTemplateFileRequest{TemplateName: "my-tpl", FilePath: "index.html", Content: "x"})
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err), "writes need buildconfigs.manage")
	assert.Contains(t, err.Error(), "buildconfigs.manage")
	read := connect.NewRequest(&pb.GetTemplateFileRequest{TemplateName: "builtin-one", FilePath: "index.html"})
	read.Header().Set("Authorization", "Bearer "+viewOnly)
	_, err = c.GetTemplateFile(ctx, read)
	require.NoError(t, err, "reads need buildconfigs.view")

	manageOnly := newKey(&pb.ApiKeyScope{RestrictPermissions: true, Permissions: []string{"buildconfigs.manage"}})
	read = connect.NewRequest(&pb.GetTemplateFileRequest{TemplateName: "builtin-one", FilePath: "index.html"})
	read.Header().Set("Authorization", "Bearer "+manageOnly)
	_, err = c.GetTemplateFile(ctx, read)
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))

	// A key limited to "other" cannot change my-tpl, which "site" uses, but can add a template
	// nothing uses yet.
	scoped := newKey(&pb.ApiKeyScope{RestrictBuildConfigs: true, BuildConfigs: []string{"other"}})
	_, err = f.put(c, scoped, &pb.PutTemplateFileRequest{TemplateName: "my-tpl", FilePath: "index.html", Content: "x"})
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
	_, err = os.Stat(filepath.Join(f.custom, "my-tpl"))
	assert.True(t, os.IsNotExist(err))
	_, err = f.put(c, scoped, &pb.PutTemplateFileRequest{TemplateName: "unused-tpl", FilePath: "index.html", Content: "x"})
	require.NoError(t, err)
}
