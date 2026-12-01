package clientapi

import (
	"context"
	"testing"

	"connectrpc.com/connect"
	pb "github.com/jamesread/StencilBox/gen/StencilBox/clientapi/v1"
	"github.com/jamesread/StencilBox/internal/buildconfigs"
	"github.com/jamesread/StencilBox/internal/iam"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHealthIssues(t *testing.T) {
	newClient, api := newIamTestClient(t)
	ctx := context.Background()
	c := newClient()

	_, err := c.ListHealthIssues(ctx, connect.NewRequest(&pb.ListHealthIssuesRequest{}))
	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))

	require.True(t, login(t, c, iam.DefaultAdminUsername, iam.DefaultAdminPassword))

	_, err = c.ListHealthIssues(ctx, connect.NewRequest(&pb.ListHealthIssuesRequest{}))
	assert.Equal(t, connect.CodeUnavailable, connect.CodeOf(err), "not started yet")

	api.buildConfigs = map[string]*buildconfigs.BuildConfig{
		"broken": {Name: "broken", ErrorMessage: "yaml: line 1", Path: "/config/buildconfigs/broken.yaml"},
	}
	api.BaseOutputDir = t.TempDir()
	runCtx, cancel := context.WithCancel(ctx)
	t.Cleanup(cancel)
	api.StartHealthChecks(runCtx, nil)

	_, err = c.RunHealthChecks(ctx, connect.NewRequest(&pb.RunHealthChecksRequest{}))
	require.NoError(t, err)

	res, err := c.ListHealthIssues(ctx, connect.NewRequest(&pb.ListHealthIssuesRequest{}))
	require.NoError(t, err)
	assert.NotEmpty(t, res.Msg.GetChecks())

	byCheck := map[string]*pb.HealthIssue{}
	for _, i := range res.Msg.GetIssues() {
		byCheck[i.GetCheckId()] = i
	}
	require.Contains(t, byCheck, "security.default_admin_password")
	require.Contains(t, byCheck, "buildconfigs.errors")
	assert.Equal(t, "/build-config/broken", byCheck["buildconfigs.errors"].GetLink())

	id := byCheck["buildconfigs.errors"].GetId()
	_, err = c.AcknowledgeHealthIssue(ctx, connect.NewRequest(&pb.AcknowledgeHealthIssueRequest{Id: id, Acknowledged: true}))
	require.NoError(t, err)

	res, err = c.ListHealthIssues(ctx, connect.NewRequest(&pb.ListHealthIssuesRequest{}))
	require.NoError(t, err)
	for _, i := range res.Msg.GetIssues() {
		assert.NotEqual(t, id, i.GetId(), "acknowledged issues are hidden by default")
	}

	_, err = c.AcknowledgeHealthIssue(ctx, connect.NewRequest(&pb.AcknowledgeHealthIssueRequest{Id: 99999, Acknowledged: true}))
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
}
