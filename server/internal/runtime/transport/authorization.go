package transport

import (
	"context"
	"errors"
	"math"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	pb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
	"github.com/kegryn/kegryn/server/internal/billing/wallet"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/observability"
	"github.com/kegryn/kegryn/server/internal/platform/knowledge"
	"github.com/kegryn/kegryn/server/internal/runtime/authorization"
	"github.com/kegryn/kegryn/server/internal/runtime/sessions"
	"github.com/kegryn/kegryn/server/internal/runtime/tools"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type authorizationServer struct {
	pb.UnimplementedControlPlaneServiceServer
	db            *pgxpool.Pool
	authorizer    *authorization.Service
	gateway       *tools.Gateway
	knowledge     *knowledge.Index
	knowledgeRepo *knowledge.Repository
}

var denied = status.Error(codes.PermissionDenied, "operation denied")

var unavailable = status.Error(codes.Unavailable, "control plane unavailable")

// CheckControlPlane is authenticated with the same workload identity as lease renewals.
func (s *authorizationServer) CheckControlPlane(
	ctx context.Context,
	req *pb.CheckControlPlaneRequest,
) (*pb.CheckControlPlaneResponse, error) {
	const version = pb.ProtocolVersion_PROTOCOL_VERSION_V1
	if req.GetProtocolVersion() != version {
		return nil, status.Error(codes.FailedPrecondition, "unsupported runtime protocol")
	}
	if err := s.db.Ping(ctx); err != nil {
		return nil, unavailable
	}
	return &pb.CheckControlPlaneResponse{ProtocolVersion: version}, nil
}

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

	grant, err := s.authorizer.Authorize(ctx, authorization.Request{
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

	result, err := s.gateway.Execute(ctx, tools.Execution{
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
	if errors.Is(err, wallet.ErrFunds) {
		return status.Error(codes.ResourceExhausted, "insufficient credit")
	}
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
	err := sessions.Renew(
		ctx, s.db,
		sqlc.RenewRuntimeSessionParams{
			SessionID:  sid,
			InstanceID: instance,
			Generation: int64(r.Generation),
		},
	)
	if errors.Is(err, sessions.ErrActivating) {
		return nil, status.Error(codes.Aborted, "activation pending")
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, status.Error(codes.FailedPrecondition, "session fenced")
	}
	if err != nil {
		return nil, toolError(err)
	}
	return &pb.RenewSessionResponse{}, nil
}
