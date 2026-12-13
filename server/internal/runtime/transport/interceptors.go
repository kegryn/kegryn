package transport

import (
	"context"
	"time"

	pb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

func authenticate(
	ctx context.Context,
	req any,
	method *grpc.UnaryServerInfo,
	handler grpc.UnaryHandler,
) (any, error) {
	p, ok := peer.FromContext(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "workload identity required")
	}
	info, ok := p.AuthInfo.(credentials.TLSInfo)
	if !ok || len(info.State.VerifiedChains) == 0 || len(info.State.PeerCertificates) == 0 {
		return nil, status.Error(codes.Unauthenticated, "verified workload identity required")
	}
	leaf := info.State.PeerCertificates[0]
	now := time.Now()
	role := "Kegryn Python control client"
	timeout := 2 * time.Second
	switch method.FullMethod {
	case pb.MediaControlService_OfferInbound_FullMethodName,
		pb.MediaControlService_ObserveInbound_FullMethodName,
		pb.MediaControlService_Attach_FullMethodName,
		pb.MediaControlService_Detach_FullMethodName:
		role = "Kegryn media controller"
		timeout = 12 * time.Second
	case pb.ControlPlaneService_AuthorizeTool_FullMethodName:
		timeout = 32 * time.Second
	case pb.ControlPlaneService_ExecuteTool_FullMethodName:
		timeout = 6 * time.Second
	case pb.ControlPlaneService_RenewSession_FullMethodName:
	default:
		return nil, denied
	}
	if leaf.Subject.CommonName != role || now.Before(leaf.NotBefore) || !now.Before(leaf.NotAfter) {
		return nil, status.Error(codes.PermissionDenied, "workload not permitted")
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return handler(ctx, req)
}
