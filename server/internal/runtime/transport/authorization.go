package transport

import (
	"context"
	"errors"
	"math"
	"strings"

	"github.com/google/uuid"
	pb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/observability"
	"github.com/kegryn/kegryn/server/internal/runtime/actions"
	"github.com/kegryn/kegryn/server/internal/runtime/authorization"
	"github.com/kegryn/kegryn/server/internal/runtime/tools"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type authorizationServer struct {
	pb.UnimplementedControlPlaneServiceServer
	queries    *sqlc.Queries
	external   *actions.Service
	authorizer *authorization.Service
	gateway    *tools.Gateway
}

var denied = status.Error(codes.PermissionDenied, "operation denied")
var unavailable = status.Error(codes.Unavailable, "control plane unavailable")

func (s *authorizationServer) AuthorizeTool(
	ctx context.Context,
	r *pb.AuthorizeToolRequest,
) (_ *pb.AuthorizeToolResponse, resultErr error) {
	ctx, finish := observability.BeginDecision(ctx, "authorization", "tool_authorize", denied)
	defer func() { finish(resultErr) }()

	sessionID, err := uuid.Parse(r.SessionId)
	if err != nil {
		return nil, denied
	}
	callID, err := uuid.Parse(r.CallId)
	if err != nil {
		return nil, denied
	}
	agentID, err := uuid.Parse(r.AgentId)
	if err != nil {
		return nil, denied
	}
	org, err := uuid.Parse(r.OrganizationId)
	if err != nil {
		return nil, denied
	}
	instance, err := uuid.Parse(r.InstanceId)
	if err != nil {
		return nil, denied
	}

	authorize := s.authorizer.Authorize
	if r.Operation == "invoke" && s.external != nil {
		authorize = s.external.Authorize
	}
	grant, err := authorize(ctx, authorization.Request{
		OrganizationID:  org,
		InstanceID:      instance,
		SessionID:       sessionID,
		CallID:          callID,
		AgentID:         agentID,
		Generation:      r.SessionGeneration,
		ToolName:        r.ToolName,
		Operation:       r.Operation,
		TaskID:          r.TaskId,
		ArgumentsDigest: r.ArgumentsDigest,
	})
	if err != nil {
		return nil, toolError(err)
	}
	return &pb.AuthorizeToolResponse{
		Token:     grant.Token,
		ExpiresAt: timestamppb.New(grant.ExpiresAt),
	}, nil
}

func (s *authorizationServer) ExecuteTool(
	ctx context.Context,
	r *pb.ExecuteToolRequest,
) (_ *pb.ExecuteToolResponse, resultErr error) {
	ctx, finish := observability.BeginDecision(ctx, "authorization", "tool_execute", denied)
	defer func() { finish(resultErr) }()

	instance, err := uuid.Parse(r.InstanceId)
	if err != nil || instance == uuid.Nil {
		return nil, denied
	}
	session, err := uuid.Parse(r.SessionId)
	if err != nil {
		return nil, denied
	}

	execute := s.gateway.Execute
	if strings.HasPrefix(r.Token, actions.Prefix) && s.external != nil {
		execute = s.external.Execute
	}
	result, err := execute(ctx, tools.Execution{
		InstanceID: instance,
		SessionID:  session,
		TaskID:     r.TaskId,
		Token:      r.Token,
		Arguments:  r.Arguments,
	})
	if err != nil {
		return nil, toolError(err)
	}
	return &pb.ExecuteToolResponse{Result: result}, nil
}

func toolError(err error) error {
	if errors.Is(err, authorization.ErrDenied) {
		return denied
	}
	return unavailable
}

func (s *authorizationServer) RenewSession(
	ctx context.Context,
	r *pb.RenewSessionRequest,
) (*pb.RenewSessionResponse, error) {
	sid, e1 := uuid.Parse(r.SessionId)
	instance, e2 := uuid.Parse(r.InstanceId)
	if e1 != nil || e2 != nil || r.Generation == 0 || r.Generation > math.MaxInt64 {
		return nil, denied
	}
	n, err := s.queries.RenewRuntimeSession(
		ctx,
		sqlc.RenewRuntimeSessionParams{
			SessionID:  sid,
			InstanceID: instance,
			Generation: int64(r.Generation),
		},
	)
	if err != nil {
		return nil, unavailable
	}
	if n != 1 {
		return nil, status.Error(codes.FailedPrecondition, "session fenced")
	}
	return &pb.RenewSessionResponse{}, nil
}
