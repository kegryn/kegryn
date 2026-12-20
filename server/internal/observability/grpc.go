package observability

import (
	"context"

	"github.com/kegryn/kegryn/server/internal/observability/metrics"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func UnaryClient(
	ctx context.Context,
	method string,
	req, reply any,
	cc *grpc.ClientConn,
	invoke grpc.UnaryInvoker,
	opts ...grpc.CallOption,
) error {
	ctx, end := Begin(ctx, "grpc_client", method, trace.SpanKindClient)
	md, _ := metadata.FromOutgoingContext(ctx)
	if md == nil {
		md = metadata.MD{}
	}
	carrier := propagation.MapCarrier{}
	propagation.TraceContext{}.Inject(ctx, carrier)
	for key, value := range carrier {
		md.Set(key, value)
	}
	err := invoke(metadata.NewOutgoingContext(ctx, md), method, req, reply, cc, opts...)
	code := status.Code(err)
	metrics.RecordRPC(ctx, "client", method, code.String())
	trace.SpanFromContext(ctx).SetAttributes(attribute.Int("rpc.grpc.status_code", int(code)))
	end(err)
	return err
}

func UnaryServer(registry *metrics.Registry) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		carrier := propagation.MapCarrier{}
		for _, key := range (propagation.TraceContext{}).Fields() {
			if values := metadata.ValueFromIncomingContext(ctx, key); len(values) > 0 {
				carrier.Set(key, values[0])
			}
		}
		ctx = propagation.TraceContext{}.Extract(metrics.WithRegistry(ctx, registry), carrier)
		ctx, end := Begin(ctx, "grpc_server", info.FullMethod, trace.SpanKindServer)
		reply, err := handler(ctx, req)
		code := status.Code(err)
		metrics.RecordRPC(ctx, "server", info.FullMethod, code.String())
		trace.SpanFromContext(ctx).SetAttributes(attribute.Int("rpc.grpc.status_code", int(code)))
		end(err)
		return reply, err
	}
}
