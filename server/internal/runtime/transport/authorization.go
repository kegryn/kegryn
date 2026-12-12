package transport

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	pb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/runtime/authorization"
	"github.com/kegryn/kegryn/server/internal/runtime/tools"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type authorizationServer struct {
	pb.UnimplementedControlPlaneServiceServer
	queries *sqlc.Queries
	keys    *authorization.Keys
	gateway *tools.Gateway
}

var denied = status.Error(codes.PermissionDenied, "operation denied")
var unavailable = status.Error(codes.Unavailable, "control plane unavailable")

func (s *authorizationServer) AuthorizeTool(ctx context.Context, r *pb.AuthorizeToolRequest) (*pb.AuthorizeToolResponse, error) {
	sid, e1 := uuid.Parse(r.SessionId)
	call, e2 := uuid.Parse(r.CallId)
	version, e3 := uuid.Parse(r.AgentId)
	if e1 != nil || e2 != nil || e3 != nil || r.SessionGeneration == 0 || r.SessionGeneration > math.MaxInt64 ||
		r.ToolName != "call_status" || r.Operation != "read" || len(r.ArgumentsDigest) != sha256.Size || len(r.TaskId) == 0 || len(r.TaskId) > 256 {
		return nil, denied
	}
	row, err := s.queries.AuthorizeToolInvocation(ctx, sqlc.AuthorizeToolInvocationParams{
		SessionID: sid, CallID: call, AgentVersionID: version, SessionGeneration: int64(r.SessionGeneration),
		ToolName: r.ToolName, Operation: r.Operation, TaskID: r.TaskId, ArgumentsDigest: r.ArgumentsDigest})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, denied
	}
	if err != nil || !row.ExpiresAt.Valid {
		return nil, unavailable
	}
	token, err := s.keys.Sign(ctx, authorization.Claims{InvocationID: row.ID, OrganizationID: row.OrganizationID, SessionID: row.SessionID,
		Generation: row.SessionGeneration, ArgumentsDigest: row.ArgumentsDigest, ExpiresAt: row.ExpiresAt.Time, Audience: authorization.Audience})
	if err != nil {
		return nil, unavailable
	}
	return &pb.AuthorizeToolResponse{Token: token, ExpiresAt: timestamppb.New(row.ExpiresAt.Time)}, nil
}

// The only registered operation is a read of the bound call's current state.
// The database returns that snapshot in the same statement that claims the token.
func (s *authorizationServer) ExecuteTool(ctx context.Context, r *pb.ExecuteToolRequest) (*pb.ExecuteToolResponse, error) {
	if string(r.Arguments) != "{}" {
		return nil, denied
	}
	row, err := s.gateway.Consume(ctx, r.Token, r.Arguments)
	if err != nil {
		return nil, denied
	}
	result, err := json.Marshal(map[string]string{"state": row.CallState})
	audit, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	defer cancel()
	_, auditErr := s.queries.CompleteToolInvocation(audit, sqlc.CompleteToolInvocationParams{ID: row.ID, OrganizationID: row.OrganizationID, Succeeded: err == nil})
	if err != nil || auditErr != nil {
		return nil, unavailable
	}
	return &pb.ExecuteToolResponse{Result: result}, nil
}

func (s *authorizationServer) RenewSession(ctx context.Context, r *pb.RenewSessionRequest) (*pb.RenewSessionResponse, error) {
	sid, e1 := uuid.Parse(r.SessionId)
	instance, e2 := uuid.Parse(r.InstanceId)
	if e1 != nil || e2 != nil || r.Generation == 0 || r.Generation > math.MaxInt64 {
		return nil, denied
	}
	n, err := s.queries.RenewRuntimeSession(ctx, sqlc.RenewRuntimeSessionParams{SessionID: sid, InstanceID: instance, Generation: int64(r.Generation)})
	if err != nil {
		return nil, unavailable
	}
	if n != 1 {
		return nil, status.Error(codes.FailedPrecondition, "session fenced")
	}
	return &pb.RenewSessionResponse{}, nil
}
