package runtime

import (
	"bufio"
	"context"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	runtimepb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const testToken = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func TestPythonRuntimeAuthentication(t *testing.T) {
	python := os.Getenv("KEGRYN_RUNTIME_TEST_PYTHON")
	if python == "" {
		t.Skip("set KEGRYN_RUNTIME_TEST_PYTHON to the Python runtime environment")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, python, "-u", "-c", `
import asyncio
import sys
from opentelemetry import trace
from runtime.bridge.service import create_server
from runtime.adapters import Provider
from types import SimpleNamespace
from runtime.adapters.verification import CredentialRejected, ModelUnavailable

async def check(key, models):
    assert trace.get_current_span().get_span_context().trace_id == 0x42
    if key != "fixture":
        raise CredentialRejected
    if models and models != (("llm", "chat"), ("tts", "voice")):
        raise ModelUnavailable

async def unexpected(*args):
    raise AssertionError("unselected adapter received a credential")

providers = {f"example-{i}": Provider(stt=object, verify=unexpected) for i in range(100)}
providers["custom"] = Provider(llm=object, tts=object, verify=check, validates_models=True)

async def run():
    server, port = await create_server(
        "127.0.0.1:0",
        sys.argv[1],
        composer=SimpleNamespace(providers=providers),
    )
    await server.start()
    print(port, flush=True)
    await server.wait_for_termination()

asyncio.run(run())
`, testToken)
	cmd.Dir = filepath.Join("..", "..", "..", "..")
	cmd.Stderr = os.Stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cancel()
		_ = cmd.Wait()
	}()
	scanner := bufio.NewScanner(stdout)
	if !scanner.Scan() {
		t.Fatalf("Python runtime exited before listening: %v", scanner.Err())
	}
	port, err := strconv.Atoi(scanner.Text())
	if err != nil || port < 1 {
		t.Fatalf("invalid Python runtime port %q", scanner.Text())
	}
	cfg := DefaultConfig(net.JoinHostPort("127.0.0.1", scanner.Text()))
	cfg.Token = testToken
	cfg.RequestTimeout = 3 * time.Second

	t.Run("valid client", func(t *testing.T) {
		connection := openTestClient(t, cfg)
		capabilities, err := connection.GetStatus(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if capabilities.RuntimeConfigured || capabilities.MediaBridgeConfigured {
			t.Fatalf("unexpected voice readiness %+v", capabilities)
		}
		if err := connection.HealthCheck(ctx); err == nil {
			t.Fatal("voice readiness succeeded before a pipeline and media bridge are configured")
		}
	})

	t.Run("provisioning through registered adapters", func(t *testing.T) {
		c := openTestClient(t, cfg)
		catalog, err := c.ListProviders(ctx)
		if err != nil || len(catalog.GetProviders()) != 101 {
			t.Fatalf("catalog: %v", err)
		}
		traced := trace.ContextWithSpanContext(ctx, trace.NewSpanContext(trace.SpanContextConfig{
			TraceID: trace.TraceID{15: 0x42}, SpanID: trace.SpanID{7: 1}, TraceFlags: trace.FlagsSampled,
		}))
		for _, tc := range []struct {
			name, key string
			models    []*runtimepb.ModelSelection
			want      runtimepb.VerificationResponse_Result
		}{
			{"custom", "fixture", nil, runtimepb.VerificationResponse_RESULT_VERIFIED},
			{"custom", "invalid", nil, runtimepb.VerificationResponse_RESULT_CREDENTIAL_REJECTED},
			{"missing", "fixture", nil, runtimepb.VerificationResponse_RESULT_UNSUPPORTED},
			{"custom", "fixture", []*runtimepb.ModelSelection{{Role: "llm", Model: "chat"}, {Role: "tts", Model: "voice"}}, runtimepb.VerificationResponse_RESULT_VERIFIED},
			{"custom", "fixture", []*runtimepb.ModelSelection{{Role: "stt", Model: "chat"}}, runtimepb.VerificationResponse_RESULT_MODEL_UNAVAILABLE},
		} {
			result, err := c.CheckProvider(traced, tc.name, tc.key, tc.models)
			if err != nil || result.GetResult() != tc.want {
				t.Fatalf("%s: got %v, want %v, err %v", tc.name, result.GetResult(), tc.want, err)
			}
		}
	})

	conn, err := grpc.NewClient(cfg.Address, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	rpc := runtimepb.NewRuntimeServiceClient(conn)
	for _, md := range []metadata.MD{
		{}, {"authorization": {"Bearer " + strings.Repeat("b", 64)}}, {"authorization": {"Bearer " + testToken, "Bearer " + testToken}},
	} {
		bad := metadata.NewOutgoingContext(ctx, md)
		if _, err := rpc.ListProviders(bad, &runtimepb.ListProvidersRequest{}); status.Code(err) != codes.Unauthenticated {
			t.Fatalf("registry: %v", err)
		}
		if _, err := rpc.StartSession(bad, &runtimepb.StartSessionRequest{}); status.Code(err) != codes.Unauthenticated {
			t.Fatalf("start: %v", err)
		}
		if _, err := rpc.StopSession(bad, &runtimepb.StopSessionRequest{}); status.Code(err) != codes.Unauthenticated {
			t.Fatalf("stop: %v", err)
		}
	}
}

func openTestClient(t *testing.T, cfg Config) *Client {
	t.Helper()
	client, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

type probeServer struct {
	runtimepb.UnimplementedControlPlaneServiceServer
	version atomic.Int32
}

func (s *probeServer) CheckControlPlane(
	ctx context.Context,
	req *runtimepb.CheckControlPlaneRequest,
) (*runtimepb.CheckControlPlaneResponse, error) {
	values := metadata.ValueFromIncomingContext(ctx, "authorization")
	if len(values) != 1 || values[0] != "Bearer "+strings.Repeat("b", 64) {
		return nil, status.Error(codes.Unauthenticated, "missing control credential")
	}
	if req.ProtocolVersion != runtimepb.ProtocolVersion_PROTOCOL_VERSION_V1 {
		return nil, status.Error(codes.FailedPrecondition, "unexpected protocol")
	}
	return &runtimepb.CheckControlPlaneResponse{ProtocolVersion: runtimepb.ProtocolVersion(s.version.Load())}, nil
}

func TestPythonControlPlaneRecovery(t *testing.T) {
	python := os.Getenv("KEGRYN_RUNTIME_TEST_PYTHON")
	if python == "" {
		t.Skip("set KEGRYN_RUNTIME_TEST_PYTHON to the Python runtime environment")
	}
	probe := new(probeServer)
	probe.version.Store(1)
	start := func(address string) (*grpc.Server, string) {
		t.Helper()
		listener, err := net.Listen("tcp", address)
		if err != nil {
			t.Fatal(err)
		}
		control := grpc.NewServer()
		runtimepb.RegisterControlPlaneServiceServer(control, probe)
		go func() { _ = control.Serve(listener) }()
		t.Cleanup(control.Stop)
		return control, listener.Addr().String()
	}
	control, address := start("127.0.0.1:0")
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, python, "-u", "-c", `
import asyncio, sys
from types import SimpleNamespace
from runtime.bridge.client import ControlPlaneClient
from runtime.bridge.service import RuntimeService, create_server

async def main():
    async with ControlPlaneClient(sys.argv[1],token="b"*64) as client:
        worker = RuntimeService(SimpleNamespace(started=True), SimpleNamespace(providers={}), object(), "relay", client)
        server, port = await create_server("127.0.0.1:0", "a"*64, servicer=worker)
        await server.start()
        print(port, flush=True)
        await server.wait_for_termination()

asyncio.run(main())
`, address)
	cmd.Dir = filepath.Join("..", "..", "..", "..")
	cmd.Stderr = os.Stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cancel()
		_ = cmd.Wait()
	}()
	scanner := bufio.NewScanner(stdout)
	if !scanner.Scan() {
		t.Fatal("worker exited before serving")
	}
	cfg := DefaultConfig(net.JoinHostPort("127.0.0.1", scanner.Text()))
	cfg.Token = testToken
	connection := openTestClient(t, cfg)
	var boot string
	wait := func(ready bool) {
		t.Helper()
		deadline, stop := context.WithTimeout(ctx, 9*time.Second)
		defer stop()
		for deadline.Err() == nil {
			state, err := connection.GetStatus(deadline)
			if err == nil && state.Ready() == ready &&
				(connection.HealthCheck(deadline) == nil) == ready {
				if boot != "" && state.InstanceID != boot {
					t.Fatal("worker restarted")
				}
				boot = state.InstanceID
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("worker did not reach ready=%t with expected identity", ready)
	}
	wait(true)
	control.Stop()
	wait(false)
	start(address)
	wait(true)
	probe.version.Store(99)
	wait(false)
	probe.version.Store(1)
	wait(true)
}

func TestPrivateRuntimeDestination(t *testing.T) {
	dial := privateDialer(netip.MustParsePrefix("172.30.7.0/24"))
	for _, address := range []string{"172.30.8.2:8090", "192.0.2.1:8090"} {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		conn, err := dial(ctx, address)
		cancel()
		if conn != nil {
			conn.Close()
		}
		if err == nil || !strings.Contains(err.Error(), "outside private gRPC network") {
			t.Fatalf("destination %s: %v", address, err)
		}
	}
}
