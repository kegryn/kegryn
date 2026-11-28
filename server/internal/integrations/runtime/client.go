package runtime

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	runtimepb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const (
	defaultRPCTimeout = 5 * time.Second
	maxMessageSize    = 1 << 20
)

var (
	ErrInvalidConfig = errors.New("runtime: invalid client configuration")
	ErrClientClosed  = errors.New("runtime: client is closed")
)

// Config configures access to the private Python runtime gRPC service.
type Config struct {
	Target  string
	Timeout time.Duration
	// DialOptions optionally replaces the default insecure transport credentials.
	// Use TLS credentials if the runtime is ever reachable outside its private network.
	DialOptions []grpc.DialOption
}

// Client owns the connection to the Python runtime.
type Client struct {
	conn    *grpc.ClientConn
	service runtimepb.RuntimeServiceClient
	timeout time.Duration
}

// RuntimeStatus reports whether the Python runtime has its execution components configured.
type RuntimeStatus struct {
	RuntimeConfigured     bool
	MediaBridgeConfigured bool
}

// NewClient creates a gRPC client for the private runtime service.
// grpc.NewClient is non-blocking; use GetRuntimeStatus or Ping to verify connectivity.
func NewClient(config Config) (*Client, error) {
	target := strings.TrimSpace(config.Target)
	if target == "" {
		return nil, fmt.Errorf("%w: target is required", ErrInvalidConfig)
	}
	if config.Timeout < 0 {
		return nil, fmt.Errorf("%w: timeout cannot be negative", ErrInvalidConfig)
	}

	timeout := config.Timeout
	if timeout == 0 {
		timeout = defaultRPCTimeout
	}

	options := append([]grpc.DialOption(nil), config.DialOptions...)
	if len(options) == 0 {
		options = append(options, grpc.WithTransportCredentials(insecure.NewCredentials()))
	}
	options = append(options,
		grpc.WithDefaultCallOptions(
			grpc.MaxCallRecvMsgSize(maxMessageSize),
			grpc.MaxCallSendMsgSize(maxMessageSize),
		),
	)

	conn, err := grpc.NewClient(target, options...)
	if err != nil {
		return nil, fmt.Errorf("runtime: create gRPC client: %w", err)
	}

	return &Client{
		conn:    conn,
		service: runtimepb.NewRuntimeServiceClient(conn),
		timeout: timeout,
	}, nil
}

// GetRuntimeStatus reports the runtime and media-bridge configuration state.
func (c *Client) GetRuntimeStatus(ctx context.Context) (*RuntimeStatus, error) {
	if c == nil || c.conn == nil {
		return nil, ErrClientClosed
	}
	if ctx == nil {
		return nil, fmt.Errorf("%w: context is required", ErrInvalidConfig)
	}

	callCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	response, err := c.service.GetRuntimeStatus(callCtx, &runtimepb.GetRuntimeStatusRequest{})
	if err != nil {
		return nil, fmt.Errorf("runtime: get status: %w", err)
	}

	return &RuntimeStatus{
		RuntimeConfigured:     response.GetRuntimeConfigured(),
		MediaBridgeConfigured: response.GetMediaBridgeConfigured(),
	}, nil
}

// Ping verifies that the runtime gRPC service responds to a status request.
func (c *Client) Ping(ctx context.Context) error {
	_, err := c.GetRuntimeStatus(ctx)
	return err
}

// Close closes the underlying gRPC connection.
func (c *Client) Close() error {
	if c == nil || c.conn == nil {
		return nil
	}
	return c.conn.Close()
}
