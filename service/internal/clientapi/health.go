package clientapi

import (
	"context"
	"errors"
	"fmt"
	"time"

	"connectrpc.com/connect"
	pb "github.com/jamesread/StencilBox/gen/StencilBox/clientapi/v1"
	"github.com/jamesread/StencilBox/internal/buildconfigs"
	sbhealth "github.com/jamesread/StencilBox/internal/health"
	"github.com/jamesread/StencilBox/internal/iam"
	armhealth "github.com/jamesread/armature-health/v2"
	"github.com/jamesread/armature-health/v2/errorlog"
	"github.com/jamesread/armature-health/v2/store"
	armlayer "github.com/jamesread/armature-iam/layer"
)

// healthCheckInterval is how often health checks run in the background.
const healthCheckInterval = 15 * time.Minute

// StartHealthChecks creates the health service and runs its checks in the background (shortly
// after startup, then every healthCheckInterval) until ctx ends.
func (c *ClientApi) StartHealthChecks(ctx context.Context, errorLog *errorlog.ErrorLog) {
	deps := sbhealth.Deps{
		DB:           c.iamDB,
		BuildConfigs: func() map[string]*buildconfigs.BuildConfig { return c.buildConfigs },
		ErrorLog:     errorLog,
		OutputDir:    c.BaseOutputDir,
	}
	if c.auth != nil {
		deps.UsesDefaultAdminPassword = func(ctx context.Context) (bool, error) {
			return iam.UsesDefaultAdminPassword(ctx, c.auth.Store), nil
		}
	}
	c.health = sbhealth.NewService(deps)
	go c.health.RunPeriodically(ctx, time.Minute, healthCheckInterval)
}

// openHealthIssueCount is the number of unacknowledged error and warning issues, for the
// navigation badge. It is 0 without system.health, when health checks are not running, or
// when the issues cannot be read.
func (c *ClientApi) openHealthIssueCount(ctx context.Context, au *armlayer.AuthenticatedUser) int32 {
	if c.health == nil || !au.HasPermission(iam.PermissionSystemHealth) {
		return 0
	}
	issues, err := c.health.ListIssues(ctx, false, false)
	if err != nil {
		return 0
	}
	return countNotableIssues(issues)
}

func countNotableIssues(issues []armhealth.IssueView) int32 {
	var n int32
	for i := range issues {
		if isNotableSeverity(issues[i].Severity) {
			n++
		}
	}
	return n
}

func isNotableSeverity(severity string) bool {
	return severity == string(armhealth.SeverityError) || severity == string(armhealth.SeverityWarning)
}

var errHealthNotRunning = connect.NewError(connect.CodeUnavailable, errors.New("health checks are not running"))

func (c *ClientApi) ListHealthIssues(ctx context.Context, req *connect.Request[pb.ListHealthIssuesRequest]) (*connect.Response[pb.ListHealthIssuesResponse], error) {
	if c.health == nil {
		return nil, errHealthNotRunning
	}
	issues, err := c.health.ListIssues(ctx, req.Msg.GetIncludeResolved(), req.Msg.GetIncludeAcknowledged())
	if err != nil {
		return nil, internalErr("list health issues", err)
	}
	checks, err := c.healthCheckStatuses(ctx)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.ListHealthIssuesResponse{Issues: healthIssuesToProto(issues), Checks: checks}), nil
}

func (c *ClientApi) RunHealthChecks(ctx context.Context, req *connect.Request[pb.RunHealthChecksRequest]) (*connect.Response[pb.RunHealthChecksResponse], error) {
	if c.health == nil {
		return nil, errHealthNotRunning
	}
	if id := req.Msg.GetCheckId(); id != "" {
		if err := c.health.Run(ctx, id); err != nil {
			return nil, connect.NewError(connect.CodeNotFound, err)
		}
	} else {
		c.health.RunAll(ctx)
	}
	checks, err := c.healthCheckStatuses(ctx)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.RunHealthChecksResponse{Checks: checks}), nil
}

func (c *ClientApi) AcknowledgeHealthIssue(ctx context.Context, req *connect.Request[pb.AcknowledgeHealthIssueRequest]) (*connect.Response[pb.AcknowledgeHealthIssueResponse], error) {
	if c.health == nil {
		return nil, errHealthNotRunning
	}
	by := ""
	if au := authUser(ctx); au != nil {
		by = au.User.Username
	}
	err := c.health.Acknowledge(ctx, req.Msg.GetId(), req.Msg.GetAcknowledged(), by)
	if errors.Is(err, store.ErrIssueNotFound) {
		return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("health issue %d not found", req.Msg.GetId()))
	}
	if err != nil {
		return nil, internalErr("acknowledge health issue", err)
	}
	return connect.NewResponse(&pb.AcknowledgeHealthIssueResponse{}), nil
}

func (c *ClientApi) healthCheckStatuses(ctx context.Context) ([]*pb.HealthCheckStatus, error) {
	statuses, err := c.health.Statuses(ctx)
	if err != nil {
		return nil, internalErr("list health checks", err)
	}
	out := make([]*pb.HealthCheckStatus, 0, len(statuses))
	for _, s := range statuses {
		out = append(out, &pb.HealthCheckStatus{
			CheckId:     s.CheckID,
			Title:       s.Title,
			LastRunUnix: s.LastRunAt,
			DurationMs:  s.DurationMs,
			Status:      s.Status,
			Error:       s.Error,
		})
	}
	return out, nil
}

func healthIssuesToProto(issues []armhealth.IssueView) []*pb.HealthIssue {
	out := make([]*pb.HealthIssue, 0, len(issues))
	for _, i := range issues {
		out = append(out, &pb.HealthIssue{
			Id:                 i.ID,
			CheckId:            i.CheckID,
			CheckTitle:         i.CheckTitle,
			IssueKey:           i.IssueKey,
			Severity:           i.Severity,
			Title:              i.Title,
			Detail:             i.Detail,
			Link:               i.Link,
			FirstSeenUnix:      i.FirstSeen,
			LastSeenUnix:       i.LastSeen,
			Occurrences:        toInt32(i.Occurrences),
			ResolvedAtUnix:     derefInt64(i.ResolvedAt),
			AcknowledgedAtUnix: derefInt64(i.AcknowledgedAt),
		})
	}
	return out
}

func derefInt64(v *int64) int64 {
	if v == nil {
		return 0
	}
	return *v
}
