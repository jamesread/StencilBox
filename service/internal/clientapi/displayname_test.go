package clientapi

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"connectrpc.com/connect"
	pb "github.com/jamesread/StencilBox/gen/StencilBox/clientapi/v1"
	"github.com/jamesread/StencilBox/internal/generator"
	"github.com/jamesread/StencilBox/internal/iam"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizeDisplayName(t *testing.T) {
	name, err := normalizeDisplayName("  Alice Smith  ")
	require.NoError(t, err)
	assert.Equal(t, "Alice Smith", name)

	name, err = normalizeDisplayName("   ")
	require.NoError(t, err)
	assert.Empty(t, name, "blank clears it")

	_, err = normalizeDisplayName(strings.Repeat("é", MaxDisplayNameLength+1))
	require.Error(t, err)

	_, err = normalizeDisplayName(strings.Repeat("é", MaxDisplayNameLength))
	require.NoError(t, err, "the limit counts characters, not bytes")

	_, err = normalizeDisplayName("bad\nname")
	require.Error(t, err)

	_, err = normalizeDisplayName("bad\xffname")
	require.Error(t, err)
}

func TestSetDisplayName(t *testing.T) {
	newClient, _ := newIamTestClient(t)
	ctx := context.Background()
	c := newClient()

	_, err := c.SetDisplayName(ctx, connect.NewRequest(&pb.SetDisplayNameRequest{DisplayName: "Guest"}))
	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))

	require.True(t, login(t, c, iam.DefaultAdminUsername, iam.DefaultAdminPassword))

	res, err := c.SetDisplayName(ctx, connect.NewRequest(&pb.SetDisplayNameRequest{DisplayName: "  The Admin "}))
	require.NoError(t, err)
	assert.Equal(t, "The Admin", res.Msg.GetDisplayName())

	status, err := c.GetStatus(ctx, connect.NewRequest(&pb.GetStatusRequest{}))
	require.NoError(t, err)
	assert.Equal(t, "The Admin", status.Msg.GetDisplayName())

	user, err := c.GetCurrentUser(ctx, connect.NewRequest(&pb.GetCurrentUserRequest{}))
	require.NoError(t, err)
	assert.Equal(t, "The Admin", user.Msg.GetDisplayName())

	_, err = c.SetDisplayName(ctx, connect.NewRequest(&pb.SetDisplayNameRequest{DisplayName: "bad\x01"}))
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))

	_, err = c.SetDisplayName(ctx, connect.NewRequest(&pb.SetDisplayNameRequest{DisplayName: ""}))
	require.NoError(t, err)
	status, err = c.GetStatus(ctx, connect.NewRequest(&pb.GetStatusRequest{}))
	require.NoError(t, err)
	assert.Empty(t, status.Msg.GetDisplayName(), "cleared")
}

func TestDisplayNamesInUsersAndBuildHistory(t *testing.T) {
	t.Setenv("STENCILBOX_BUILD_URL_BASE", "")
	newClient, api := newIamTestClient(t)
	ctx := context.Background()
	c := newClient()
	require.True(t, login(t, c, iam.DefaultAdminUsername, iam.DefaultAdminPassword))

	_, err := c.SetDisplayName(ctx, connect.NewRequest(&pb.SetDisplayNameRequest{DisplayName: "The Admin"}))
	require.NoError(t, err)
	_, err = c.CreateUser(ctx, connect.NewRequest(&pb.CreateUserRequest{Username: "plain"}))
	require.NoError(t, err)

	users, err := c.GetUsers(ctx, connect.NewRequest(&pb.GetUsersRequest{}))
	require.NoError(t, err)
	byName := map[string]*pb.IamUser{}
	for _, u := range users.Msg.GetUsers() {
		byName[u.GetUsername()] = u
	}
	assert.Equal(t, "The Admin", byName[iam.DefaultAdminUsername].GetDisplayName())
	assert.Empty(t, byName["plain"].GetDisplayName())

	user, err := c.GetUser(ctx, connect.NewRequest(&pb.GetUserRequest{UserId: byName[iam.DefaultAdminUsername].GetId()}))
	require.NoError(t, err)
	assert.Equal(t, "The Admin", user.Msg.GetUser().GetDisplayName())

	api.historyPath = filepath.Join(t.TempDir(), buildHistoryFilename)
	api.buildHistory = map[string][]*pb.BuildHistoryEntry{}
	api.recordBuildHistory("site", &generator.BuildStatus{Message: "ok"}, "site-out", iam.DefaultAdminUsername, false, 0)
	api.recordBuildHistory("site", &generator.BuildStatus{Message: "ok"}, "site-out", "", true, 0)

	history, err := c.GetBuildHistory(ctx, connect.NewRequest(&pb.GetBuildHistoryRequest{ConfigName: "site"}))
	require.NoError(t, err)
	entries := history.Msg.GetEntries()
	require.Len(t, entries, 2)
	assert.True(t, entries[0].GetIsAutoRebuild(), "most recent first")
	assert.Empty(t, entries[0].GetBuiltBy())
	assert.Equal(t, iam.DefaultAdminUsername, entries[1].GetBuiltBy())
	assert.Equal(t, "The Admin", entries[1].GetBuiltByDisplayName())
	assert.Equal(t, "site-out", entries[1].GetOutputDir())
	assert.Empty(t, entries[1].GetBuildUrl(), "no URL base set")
	assert.Empty(t, api.buildHistory["site"][1].GetBuiltByDisplayName(), "stored history is not changed")
}

func TestDisplayNameMapsWithoutDatabase(t *testing.T) {
	api := &ClientApi{}
	assert.Empty(t, api.displayNames(context.Background()))
	assert.Empty(t, api.displayNamesByUsername(context.Background()))
}
