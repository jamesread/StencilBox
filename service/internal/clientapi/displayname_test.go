package clientapi

import (
	"context"
	"strings"
	"testing"

	"connectrpc.com/connect"
	pb "github.com/jamesread/StencilBox/gen/StencilBox/clientapi/v1"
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
