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
	"testing"
	"time"

	runtimepb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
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
from runtime.service import create_server
from runtime.tls import server_credentials

async def run():
    server, port = await create_server("127.0.0.1:0", server_credentials())
    await server.start()
    print(port, flush=True)
    await server.wait_for_termination()

asyncio.run(run())
`)
	cmd.Dir = filepath.Join("..", "..", "..", "..")
	cmd.Env = append(os.Environ(),
		"RUNTIME_TLS_CA_FILE="+ca.certFile,
		"RUNTIME_TLS_CERT_FILE="+server.certFile,
		"RUNTIME_TLS_KEY_FILE="+server.keyFile,
	)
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
		_, err = runtimepb.NewRuntimeServiceClient(connection).GetRuntimeStatus(rpcCtx, &runtimepb.GetRuntimeStatusRequest{})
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
