package transport

import (
	"context"
	"strings"
	"testing"

	pb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func TestServiceRoles(t *testing.T) {
	control, media := strings.Repeat("a", 64), strings.Repeat("b", 64)
	interceptor := authenticate(control, media)
	for _, service := range []*grpc.ServiceDesc{&pb.ControlPlaneService_ServiceDesc, &pb.MediaControlService_ServiceDesc} {
		valid, wrong := control, media
		if service == &pb.MediaControlService_ServiceDesc {
			valid, wrong = media, control
		}
		for _, method := range service.Methods {
			name := "/" + service.ServiceName + "/" + method.MethodName
			t.Run(name, func(t *testing.T) {
				for _, tc := range []struct {
					values  []string
					allowed bool
				}{
					{nil, false},
					{[]string{"Bearer " + wrong}, false},
					{[]string{valid}, false},
					{[]string{"Bearer " + valid, "Bearer " + valid}, false},
					{[]string{"Bearer " + valid}, true},
				} {
					ctx := metadata.NewIncomingContext(t.Context(), metadata.MD{"authorization": tc.values})
					called := false
					_, err := interceptor(ctx, nil, &grpc.UnaryServerInfo{FullMethod: name}, func(ctx context.Context, _ any) (any, error) {
						called = true
						if _, ok := ctx.Deadline(); !ok {
							t.Error("missing RPC deadline")
						}
						return nil, nil
					})
					if called != tc.allowed || (err == nil) != tc.allowed || (!tc.allowed && status.Code(err) != codes.Unauthenticated) {
						t.Fatalf("allowed=%v called=%v err=%v", tc.allowed, called, err)
					}
				}
			})
		}
	}
}

func TestInvalidServiceConfiguration(t *testing.T) {
	token := strings.Repeat("a", 64)
	for _, other := range []string{"", token, "short", strings.Repeat("Z", 64)} {
		if _, err := New(token, other, nil, nil, nil); err == nil || !strings.Contains(err.Error(), "tokens") {
			t.Fatal("accepted invalid credential configuration")
		}
	}
}
