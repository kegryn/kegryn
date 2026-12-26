package transport

import (
	"context"
	"crypto/subtle"
	"time"

	pb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func authenticate(control, media string) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, method *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		token := control
		timeout := 2 * time.Second
		switch method.FullMethod {
		case pb.MediaControlService_OfferInbound_FullMethodName,
			pb.MediaControlService_ObserveInbound_FullMethodName,
			pb.MediaControlService_Attach_FullMethodName,
			pb.MediaControlService_Detach_FullMethodName:
			token = media
			timeout = 12 * time.Second
		case pb.ControlPlaneService_SearchKnowledge_FullMethodName:
			timeout = 4 * time.Second
		case pb.ControlPlaneService_CheckControlPlane_FullMethodName,
			pb.ControlPlaneService_AuthorizeTool_FullMethodName,
			pb.ControlPlaneService_ExecuteTool_FullMethodName,
			pb.ControlPlaneService_RenewSession_FullMethodName:
		default:
			return nil, denied
		}
		values := metadata.ValueFromIncomingContext(ctx, "authorization")
		if len(values) != 1 || token == "" ||
			subtle.ConstantTimeCompare([]byte(values[0]), []byte("Bearer "+token)) != 1 {
			return nil, status.Error(codes.Unauthenticated, "invalid service credential")
		}
		ctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		return handler(ctx, req)
	}
}
