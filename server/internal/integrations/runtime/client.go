package runtime

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"os"
	"time"

	runtimepb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
	"github.com/kegryn/kegryn/server/internal/observability"
	"google.golang.org/grpc"
	"google.golang.org/grpc/backoff"
	"google.golang.org/grpc/credentials"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

// Only status probes can be replayed. Preserve ambiguous start/stop outcomes.
const statusRetryPolicy = `{
    "methodConfig": [{
        "name": [{"service": "kegryn.runtime.RuntimeService", "method": "GetRuntimeStatus"}],
        "retryPolicy": {
            "maxAttempts": 2,
            "initialBackoff": "0.1s",
            "maxBackoff": "0.2s",
            "backoffMultiplier": 2,
            "retryableStatusCodes": ["UNAVAILABLE"]
        }
    }]
}`

// Client communicates with the private Python runtime control plane.
type Client struct {
	endpoint string
	conn     *grpc.ClientConn
	rpc      runtimepb.RuntimeServiceClient
	health   healthpb.HealthClient
	timeout  time.Duration
}

// New initializes a lazy gRPC connection using mutual TLS.
// Use HealthCheck to verify remote readiness.
func New(cfg Config) (*Client, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	transport := fileTransportCredentials{config: cfg}
	if _, err := transport.loadTLSConfig(); err != nil {
		return nil, err
	}
	conn, err := grpc.NewClient(cfg.Address,
		grpc.WithNoProxy(),
		grpc.WithConnectParams(grpc.ConnectParams{
			Backoff: backoff.Config{
				BaseDelay:  250 * time.Millisecond,
				Multiplier: 1.6,
				Jitter:     0.2,
				MaxDelay:   5 * time.Second,
			},
			MinConnectTimeout: 2 * time.Second,
		}),
		grpc.WithDisableServiceConfig(),
		grpc.WithDefaultServiceConfig(statusRetryPolicy),
		grpc.WithChainUnaryInterceptor(observability.UnaryClient),
		grpc.WithTransportCredentials(&transport),
	)
	if err != nil {
		return nil, fmt.Errorf("initialize runtime connection: %w", err)
	}
	return &Client{
		endpoint: cfg.Address,
		conn:     conn,
		rpc:      runtimepb.NewRuntimeServiceClient(conn),
		health:   healthpb.NewHealthClient(conn),
		timeout:  cfg.RequestTimeout,
	}, nil
}

func (c *Client) Close() error {
	return c.conn.Close()
}

func (c *Client) requestContext(ctx context.Context) (context.Context, context.CancelFunc, error) {
	if ctx == nil {
		return nil, nil, fmt.Errorf("runtime context is required")
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	return ctx, cancel, nil
}

// Read the managed files on every handshake so reconnects pick up renewals.
type fileTransportCredentials struct {
	config Config
}

func (c *fileTransportCredentials) ClientHandshake(ctx context.Context, authority string, conn net.Conn) (net.Conn, credentials.AuthInfo, error) {
	cfg, err := c.loadTLSConfig()
	if err != nil {
		_ = conn.Close()
		return nil, nil, err
	}
	return credentials.NewTLS(cfg).ClientHandshake(ctx, authority, conn)
}

func (c *fileTransportCredentials) ServerHandshake(net.Conn) (net.Conn, credentials.AuthInfo, error) {
	return nil, nil, errors.New("runtime TLS credentials are client-only")
}

func (c *fileTransportCredentials) Info() credentials.ProtocolInfo {
	return credentials.ProtocolInfo{SecurityProtocol: "tls", SecurityVersion: "1.3", ServerName: c.config.ServerName}
}

func (c *fileTransportCredentials) Clone() credentials.TransportCredentials {
	clone := *c
	return &clone
}

func (c *fileTransportCredentials) OverrideServerName(name string) error {
	c.config.ServerName = name
	return nil
}

func (c *fileTransportCredentials) loadTLSConfig() (*tls.Config, error) {
	cfg := c.config
	ca, err := os.ReadFile(cfg.CAFile)
	if err != nil {
		return nil, fmt.Errorf("read runtime CA: %w", err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(ca) {
		return nil, errors.New("runtime CA contains no valid certificates")
	}

	certPEM, err := os.ReadFile(cfg.CertFile)
	if err != nil {
		return nil, fmt.Errorf("read runtime client certificate: %w", err)
	}
	keyPEM := certPEM
	if cfg.KeyFile != cfg.CertFile {
		keyPEM, err = os.ReadFile(cfg.KeyFile)
		if err != nil {
			return nil, fmt.Errorf("read runtime client key: %w", err)
		}
	}
	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, fmt.Errorf("load runtime client certificate: %w", err)
	}
	return &tls.Config{
		MinVersion:   tls.VersionTLS13,
		RootCAs:      roots,
		Certificates: []tls.Certificate{cert},
		ServerName:   cfg.ServerName,
	}, nil
}

// StartSession admits a session with its saved configuration on the assigned runtime.
func (c *Client) StartSession(ctx context.Context, req *runtimepb.StartSessionRequest) (*runtimepb.StartSessionResponse, error) {
	ctx, cancel, err := c.requestContext(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	return c.rpc.StartSession(ctx, req)
}

// StopSession terminates only the specified generation.
func (c *Client) StopSession(ctx context.Context, req *runtimepb.StopSessionRequest) (*runtimepb.StopSessionResponse, error) {
	ctx, cancel, err := c.requestContext(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	return c.rpc.StopSession(ctx, req)
}

func (c *Client) Endpoint() string { return c.endpoint }

// NewMediaController dials Go using the signaling adapter's dedicated identity.
func NewMediaController(cfg Config) (*grpc.ClientConn, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	transport := fileTransportCredentials{config: cfg}
	if _, err := transport.loadTLSConfig(); err != nil {
		return nil, err
	}
	return grpc.NewClient(cfg.Address,
		grpc.WithNoProxy(),
		grpc.WithConnectParams(grpc.ConnectParams{
			Backoff: backoff.Config{
				BaseDelay:  250 * time.Millisecond,
				Multiplier: 1.6,
				Jitter:     0.2,
				MaxDelay:   5 * time.Second,
			},
			MinConnectTimeout: 2 * time.Second,
		}),
		// Only status probes can be replayed. Preserve ambiguous start/stop outcomes.
		grpc.WithDisableServiceConfig(),
		grpc.WithDefaultServiceConfig(`{"methodConfig":[{
 "name":[{"service":"kegryn.runtime.RuntimeService","method":"GetRuntimeStatus"}],
 "retryPolicy":{"maxAttempts":2,"initialBackoff":"0.1s","maxBackoff":"0.2s",
 "backoffMultiplier":2,"retryableStatusCodes":["UNAVAILABLE"]}
 }]}`),
		grpc.WithChainUnaryInterceptor(observability.UnaryClient),
		grpc.WithTransportCredentials(&transport),
	)
}
