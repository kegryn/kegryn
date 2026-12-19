package runtime

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"syscall"
	"time"

	runtimepb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
	"github.com/kegryn/kegryn/server/internal/observability"
	"google.golang.org/grpc"
	"google.golang.org/grpc/backoff"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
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

// New initializes a lazy gRPC connection on the private bridge.
// Use HealthCheck to verify remote readiness.
func New(cfg Config) (*Client, error) {
	conn, err := dial(cfg, netip.MustParsePrefix("172.30.7.0/24"))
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
	return dial(cfg, netip.MustParsePrefix("172.30.8.2/32"))
}

// Check the resolved destination before connecting. Never send credentials
// through a public DNS fallback or another interface on a multihomed peer.
func privateDialer(subnet netip.Prefix) func(context.Context, string) (net.Conn, error) {
	d := net.Dialer{ControlContext: func(_ context.Context, _, address string, _ syscall.RawConn) error {
		peer, err := netip.ParseAddrPort(address)
		if err != nil || (!peer.Addr().IsLoopback() && !subnet.Contains(peer.Addr())) {
			return fmt.Errorf("outside private gRPC network")
		}
		return nil
	}}
	return func(ctx context.Context, address string) (net.Conn, error) { return d.DialContext(ctx, "tcp", address) }
}

func dial(cfg Config, subnet netip.Prefix) (*grpc.ClientConn, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	authenticate := func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoke grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		md, _ := metadata.FromOutgoingContext(ctx)
		if md == nil {
			md = metadata.MD{}
		}
		md.Set("authorization", "Bearer "+cfg.Token)
		return invoke(metadata.NewOutgoingContext(ctx, md), method, req, reply, cc, opts...)
	}
	return grpc.NewClient(cfg.Address,
		grpc.WithNoProxy(),
		grpc.WithContextDialer(privateDialer(subnet)),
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
		grpc.WithDefaultServiceConfig(statusRetryPolicy),
		grpc.WithChainUnaryInterceptor(authenticate, observability.UnaryClient),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
}
