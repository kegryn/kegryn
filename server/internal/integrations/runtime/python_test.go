package runtime

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	runtimepb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

func TestPythonRuntimeMTLS(t *testing.T) {
	python := os.Getenv("KEGRYN_RUNTIME_TEST_PYTHON")
	if python == "" {
		t.Skip("set KEGRYN_RUNTIME_TEST_PYTHON to the Python runtime environment")
	}

	dir := t.TempDir()
	ca := issueCertificate(t, dir, "ca", x509.ExtKeyUsageAny, testCertificate{})
	otherCA := issueCertificate(t, dir, "other-ca", x509.ExtKeyUsageAny, testCertificate{})
	server := issueCertificate(t, dir, "runtime", x509.ExtKeyUsageServerAuth, ca)
	client := issueCertificate(t, dir, "client", x509.ExtKeyUsageClientAuth, ca)
	untrustedClient := issueCertificate(t, dir, "untrusted", x509.ExtKeyUsageClientAuth, otherCA)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, python, "-u", "-c", `
import asyncio
import sys
from pathlib import Path
from opentelemetry import trace
from runtime.bridge.service import create_server, server_credentials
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
        server_credentials(*map(Path, sys.argv[1:])),
        composer=SimpleNamespace(providers=providers),
    )
    await server.start()
    print(port, flush=True)
    await server.wait_for_termination()

asyncio.run(run())
`, ca.certFile, server.certFile, server.keyFile)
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
	cfg.CAFile, cfg.ServerName = ca.certFile, "runtime"
	cfg.CertFile, cfg.KeyFile = client.certFile, client.keyFile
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

	t.Run("registry requires control identity", func(t *testing.T) {
		if _, err := openTestClient(t, cfg).ListProviders(ctx); status.Code(err) != codes.PermissionDenied {
			t.Fatalf("unexpected registry access: %v", err)
		}
	})

	t.Run("provisioning through registered adapters", func(t *testing.T) {
		control := issueCertificate(t, dir, "Kegryn Go runtime client", x509.ExtKeyUsageClientAuth, ca)
		config := cfg
		config.CertFile, config.KeyFile = control.certFile, control.keyFile
		c := openTestClient(t, config)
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

	for _, test := range []struct {
		name   string
		change func(*Config)
	}{
		{"wrong server name", func(cfg *Config) { cfg.ServerName = "other" }},
		{"untrusted server CA", func(cfg *Config) { cfg.CAFile = otherCA.certFile }},
		{"untrusted client CA", func(cfg *Config) {
			cfg.CertFile, cfg.KeyFile = untrustedClient.certFile, untrustedClient.keyFile
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			bad := cfg
			test.change(&bad)
			_, err := openTestClient(t, bad).GetStatus(ctx)
			if status.Code(err) != codes.Unavailable {
				t.Fatalf("expected a TLS connection failure, got %v", err)
			}
		})
	}

	t.Run("missing client certificate", func(t *testing.T) {
		roots := x509.NewCertPool()
		roots.AddCert(ca.cert)
		connection, err := grpc.NewClient(cfg.Address, grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{
			MinVersion: tls.VersionTLS13,
			RootCAs:    roots,
			ServerName: cfg.ServerName,
		})))
		if err != nil {
			t.Fatal(err)
		}
		defer connection.Close()
		rpcCtx, cancel := context.WithTimeout(ctx, cfg.RequestTimeout)
		defer cancel()
		_, err = runtimepb.NewRuntimeServiceClient(connection).
			GetRuntimeStatus(rpcCtx, &runtimepb.GetRuntimeStatusRequest{})
		if status.Code(err) != codes.Unavailable {
			t.Fatalf("expected a TLS connection failure, got %v", err)
		}
	})

	t.Run("reloads mounted credentials", func(t *testing.T) {
		pending := openTestClient(t, cfg)
		renewed := filepath.Join(dir, "renewed")
		if err := os.Mkdir(renewed, 0700); err != nil {
			t.Fatal(err)
		}
		server := issueCertificate(t, renewed, "runtime", x509.ExtKeyUsageServerAuth, otherCA)
		client := issueCertificate(t, renewed, "client", x509.ExtKeyUsageClientAuth, otherCA)
		for target, source := range map[string]string{
			cfg.CAFile:                        otherCA.certFile,
			cfg.CertFile:                      client.certFile,
			cfg.KeyFile:                       client.keyFile,
			filepath.Join(dir, "runtime.crt"): server.certFile,
			filepath.Join(dir, "runtime.key"): server.keyFile,
		} {
			if err := os.Rename(source, target); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := pending.GetStatus(ctx); err != nil {
			t.Fatalf("reloaded credentials failed against the running Python server: %v", err)
		}
	})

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

type testCertificate struct {
	certFile string
	keyFile  string
	cert     *x509.Certificate
	key      *ecdsa.PrivateKey
}

func issueCertificate(t *testing.T, dir, name string, usage x509.ExtKeyUsage, issuer testCertificate) testCertificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	template := &x509.Certificate{
		Subject:               pkix.Name{CommonName: name},
		NotBefore:             now.Add(-time.Minute),
		NotAfter:              now.Add(time.Hour),
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageDigitalSignature,
		IsCA:                  issuer.cert == nil,
	}
	if template.IsCA {
		template.KeyUsage |= x509.KeyUsageCertSign
		issuer.cert, issuer.key = template, key
	} else {
		template.ExtKeyUsage = []x509.ExtKeyUsage{usage}
		template.DNSNames = []string{name}
	}
	der, err := x509.CreateCertificate(rand.Reader, template, issuer.cert, &key.PublicKey, issuer.key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	certFile, keyFile := filepath.Join(dir, name+".crt"), filepath.Join(dir, name+".key")
	for path, block := range map[string]*pem.Block{
		certFile: {Type: "CERTIFICATE", Bytes: der},
		keyFile:  {Type: "PRIVATE KEY", Bytes: keyDER},
	} {
		if err := os.WriteFile(path, pem.EncodeToMemory(block), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return testCertificate{certFile: certFile, keyFile: keyFile, cert: cert, key: key}
}

// probeServer observes the certificate actually used by the Python gRPC channel.
type probeServer struct {
	runtimepb.UnimplementedControlPlaneServiceServer
	version atomic.Int32
	serial  atomic.Int64
}

func (s *probeServer) CheckControlPlane(
	ctx context.Context,
	req *runtimepb.CheckControlPlaneRequest,
) (*runtimepb.CheckControlPlaneResponse, error) {
	p, ok := peer.FromContext(ctx)
	if !ok || req.ProtocolVersion != runtimepb.ProtocolVersion_PROTOCOL_VERSION_V1 {
		return nil, status.Error(codes.FailedPrecondition, "unexpected protocol")
	}
	leaf := p.AuthInfo.(credentials.TLSInfo).State.PeerCertificates[0]
	s.serial.Store(leaf.SerialNumber.Int64())
	return &runtimepb.CheckControlPlaneResponse{ProtocolVersion: runtimepb.ProtocolVersion(s.version.Load())}, nil
}

func TestPythonControlPlaneRecovery(t *testing.T) {
	python := os.Getenv("KEGRYN_RUNTIME_TEST_PYTHON")
	if python == "" {
		t.Skip("set KEGRYN_RUNTIME_TEST_PYTHON to the Python runtime environment")
	}
	dir := t.TempDir()
	ca := issueCertificate(t, dir, "ca", x509.ExtKeyUsageAny, testCertificate{})
	server := issueCertificate(t, dir, "server", x509.ExtKeyUsageServerAuth, ca)
	runtime := issueCertificate(t, dir, "runtime", x509.ExtKeyUsageServerAuth, ca)
	client := issueCertificate(t, dir, "client", x509.ExtKeyUsageClientAuth, ca)
	identity := issueCertificate(t, dir, "python", x509.ExtKeyUsageClientAuth, ca)
	mount := func(cert testCertificate) {
		t.Helper()
		var data []byte
		for _, path := range []string{cert.certFile, cert.keyFile} {
			part, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			data = append(data, part...)
		}
		tmp := filepath.Join(dir, "next.pem")
		if err := os.WriteFile(tmp, data, 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(tmp, filepath.Join(dir, "control.pem")); err != nil {
			t.Fatal(err)
		}
	}
	mount(identity)
	pair, err := tls.LoadX509KeyPair(server.certFile, server.keyFile)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(ca.cert)
	probe := new(probeServer)
	probe.version.Store(1)
	start := func(address string) (*grpc.Server, string) {
		t.Helper()
		listener, err := net.Listen("tcp", address)
		if err != nil {
			t.Fatal(err)
		}
		control := grpc.NewServer(grpc.Creds(credentials.NewTLS(&tls.Config{
			MinVersion:   tls.VersionTLS13,
			Certificates: []tls.Certificate{pair},
			ClientCAs:    roots,
			ClientAuth:   tls.RequireAndVerifyClientCert,
		})))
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
from pathlib import Path
from types import SimpleNamespace
from runtime.bridge.client import ControlPlaneClient
from runtime.bridge.service import RuntimeService, create_server, server_credentials

async def main():
    root = Path(sys.argv[1])
    cert = root / "control.pem"
    ca = root / "ca.crt"
    tls = server_credentials(ca, root / "runtime.crt", root / "runtime.key")
    async with ControlPlaneClient(sys.argv[2], client_certificate=cert, client_key=cert, server_ca=ca) as client:
        worker = RuntimeService(SimpleNamespace(started=True), SimpleNamespace(providers={}), object(), "relay", client)
        server, port = await create_server("127.0.0.1:0", tls, servicer=worker)
        await server.start()
        print(port, flush=True)
        await server.wait_for_termination()

asyncio.run(main())
`, dir, address)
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
	cfg.ServerName = runtime.cert.Subject.CommonName
	cfg.CAFile = ca.certFile
	cfg.CertFile = client.certFile
	cfg.KeyFile = client.keyFile
	connection := openTestClient(t, cfg)
	var boot string
	wait := func(ready bool, cert testCertificate) {
		t.Helper()
		deadline, stop := context.WithTimeout(ctx, 9*time.Second)
		defer stop()
		for deadline.Err() == nil {
			state, err := connection.GetStatus(deadline)
			if err == nil && state.Ready() == ready && probe.serial.Load() == cert.cert.SerialNumber.Int64() &&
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
	wait(true, identity)
	control.Stop()
	wait(false, identity)
	start(address)
	wait(true, identity)
	probe.version.Store(99)
	wait(false, identity)
	probe.version.Store(1)
	wait(true, identity)
	replacement := issueCertificate(t, dir, "replacement", x509.ExtKeyUsageClientAuth, ca)
	mount(replacement)
	wait(true, replacement)
}
