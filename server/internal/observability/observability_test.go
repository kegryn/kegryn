package observability

import (
	"context"
	"math"
	"net"
	"testing"

	"go.opentelemetry.io/otel"
	collector "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	"google.golang.org/grpc"
)

type receiver struct {
	collector.UnimplementedTraceServiceServer
	requests chan *collector.ExportTraceServiceRequest
}

func (r *receiver) Export(ctx context.Context, req *collector.ExportTraceServiceRequest) (*collector.ExportTraceServiceResponse, error) {
	r.requests <- req
	return &collector.ExportTraceServiceResponse{}, nil
}

func TestShutdownFlushesTraces(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer()
	sink := &receiver{requests: make(chan *collector.ExportTraceServiceRequest, 2)}
	collector.RegisterTraceServiceServer(server, sink)
	go server.Serve(listener)
	defer server.Stop()
	oldProvider, oldPropagator := otel.GetTracerProvider(), otel.GetTextMapPropagator()
	defer otel.SetTracerProvider(oldProvider)
	defer otel.SetTextMapPropagator(oldPropagator)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	obs, err := Start(ctx, Config{LogLevel: "warn", TraceEndpoint: "http://" + listener.Addr().String(), TraceSampleRatio: 1}, "worker", "test")
	if err != nil {
		t.Fatal(err)
	}
	_, span := otel.Tracer("test").Start(ctx, "queue.claim")
	span.End()
	cancel()
	obs.Shutdown()
	select {
	case req := <-sink.requests:
		rs := req.ResourceSpans[0]
		if rs.ScopeSpans[0].Spans[0].Name != "queue.claim" {
			t.Fatal("missing span")
		}
		for _, a := range rs.Resource.Attributes {
			if a.Key == "service.name" && a.Value.GetStringValue() == "kegryn-worker" {
				return
			}
		}
		t.Error("missing worker identity")
	default:
		t.Fatal("no spans flushed")
	}
}

func TestInvalidSettings(t *testing.T) {
	for _, cfg := range []Config{
		{LogLevel: "verbose"},
		{LogLevel: "info", TraceSampleRatio: math.NaN()},
		{LogLevel: "info", TraceSampleRatio: 1.1},
		{LogLevel: "info", TraceEndpoint: "http://user:pass@alloy:4317"},
		{LogLevel: "info", TraceEndpoint: "alloy:4317"},
	} {
		if _, err := cfg.validate(); err == nil {
			t.Error("invalid settings accepted")
		}
	}
}
