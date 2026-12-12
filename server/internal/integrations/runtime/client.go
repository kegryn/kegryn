package runtime

import (
	"context"
	"fmt"
	"time"

	runtimepb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
	"google.golang.org/grpc"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

// Client communicates with the private Python runtime control plane.
type Client struct {
	conn    *grpc.ClientConn
	rpc     runtimepb.RuntimeServiceClient
	health  healthpb.HealthClient
	timeout time.Duration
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
		grpc.WithTransportCredentials(&transport),
	)
	if err != nil {
		return nil, fmt.Errorf("initialize runtime connection: %w", err)
	}
	return &Client{
		conn:    conn,
		rpc:     runtimepb.NewRuntimeServiceClient(conn),
		health:  healthpb.NewHealthClient(conn),
		timeout: cfg.RequestTimeout,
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
