package transport

import (
	"context"

	runtimepb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type authorizationServer struct {
	runtimepb.UnimplementedControlPlaneServiceServer
}

// AuthorizeTool remains fail-closed until the domain authorizer is wired.
func (*authorizationServer) AuthorizeTool(context.Context, *runtimepb.AuthorizeToolRequest) (*runtimepb.AuthorizeToolResponse, error) {
	return nil, status.Error(codes.Unavailable, "tool authorization is not configured")
}
