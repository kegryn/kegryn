package runtime

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	runtimepb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

var (
	ErrAuthorizationDenied  = errors.New("runtime: tool authorization denied")
	ErrInvalidAuthorization = errors.New("runtime: invalid tool authorization")
)

// ToolAuthorizationRequest identifies one tool operation within a call and task.
type ToolAuthorizationRequest struct {
	CallID    string
	AgentID   string
	TaskID    string
	ToolName  string
	Operation string
}

// ToolAuthorization contains the short-lived credential returned to the runtime.
type ToolAuthorization struct {
	Token     string
	ExpiresAt time.Time
}

// ToolAuthorizer is implemented by the control-plane authorization module.
// The integration deliberately does not define tenant policy or token semantics.
type ToolAuthorizer interface {
	AuthorizeTool(context.Context, ToolAuthorizationRequest) (ToolAuthorization, error)
}

type authorizationServer struct {
	runtimepb.UnimplementedControlPlaneServiceServer
	authorizer ToolAuthorizer
}

// RegisterControlPlaneServer registers the Go control-plane implementation
// consumed by the Python runtime.
func RegisterControlPlaneServer(registrar grpc.ServiceRegistrar, authorizer ToolAuthorizer) error {
	if registrar == nil {
		return fmt.Errorf("%w: gRPC service registrar is required", ErrInvalidAuthorization)
	}
	if authorizer == nil {
		return fmt.Errorf("%w: tool authorizer is required", ErrInvalidAuthorization)
	}

	runtimepb.RegisterControlPlaneServiceServer(registrar, &authorizationServer{
		authorizer: authorizer,
	})
	return nil
}

func (s *authorizationServer) AuthorizeTool(
	ctx context.Context,
	request *runtimepb.AuthorizeToolRequest,
) (*runtimepb.AuthorizeToolResponse, error) {
	if request == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	input := ToolAuthorizationRequest{
		CallID:    strings.TrimSpace(request.GetCallId()),
		AgentID:   strings.TrimSpace(request.GetAgentId()),
		TaskID:    strings.TrimSpace(request.GetTaskId()),
		ToolName:  strings.TrimSpace(request.GetToolName()),
		Operation: strings.TrimSpace(request.GetOperation()),
	}
	if input.CallID == "" || input.AgentID == "" || input.TaskID == "" ||
		input.ToolName == "" || input.Operation == "" {
		return nil, status.Error(codes.InvalidArgument, "call, agent, task, tool, and operation are required")
	}

	authorization, err := s.authorizer.AuthorizeTool(ctx, input)
	if err != nil {
		if errors.Is(err, ErrAuthorizationDenied) {
			return nil, status.Error(codes.PermissionDenied, "tool operation is not authorized")
		}
		if errors.Is(err, context.Canceled) {
			return nil, status.Error(codes.Canceled, "authorization request canceled")
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, status.Error(codes.DeadlineExceeded, "authorization request deadline exceeded")
		}
		return nil, status.Error(codes.Internal, "tool authorization failed")
	}

	if strings.TrimSpace(authorization.Token) == "" ||
		!authorization.ExpiresAt.After(time.Now()) {
		return nil, status.Error(codes.Internal, "authorizer returned an invalid credential")
	}

	return &runtimepb.AuthorizeToolResponse{
		Token:     authorization.Token,
		ExpiresAt: timestamppb.New(authorization.ExpiresAt.UTC()),
	}, nil
}
