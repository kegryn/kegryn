// Package nats provides Kegryn's NATS and JetStream integration.
package nats

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	natsgo "github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

var (
	ErrInvalidConfig = errors.New("nats: invalid client configuration")
	ErrClientClosed  = errors.New("nats: client is closed")
)

// Config defines connection settings for the private NATS deployment.
type Config struct {
	Servers        []string
	Name           string
	ConnectTimeout time.Duration
	ReconnectWait  time.Duration
	MaxReconnects  int
	DrainTimeout   time.Duration
	MaxPayloadSize int
}

// Client owns the NATS connection and its JetStream API context.
type Client struct {
	conn           *natsgo.Conn
	jetstream      jetstream.JetStream
	maxPayloadSize int
	closeOnce      sync.Once
}

// NewClient connects to NATS and initializes the JetStream API context.
// It does not create streams or consumers; provisioning is always explicit.
func NewClient(config Config) (*Client, error) {
	servers := make([]string, 0, len(config.Servers))
	for _, server := range config.Servers {
		server = strings.TrimSpace(server)
		if server == "" {
			return nil, fmt.Errorf("%w: server URL cannot be empty", ErrInvalidConfig)
		}
		servers = append(servers, server)
	}
	if len(servers) == 0 {
		return nil, fmt.Errorf("%w: at least one server URL is required", ErrInvalidConfig)
	}

	if config.ConnectTimeout <= 0 {
		config.ConnectTimeout = 5 * time.Second
	}
	if config.ReconnectWait <= 0 {
		config.ReconnectWait = 2 * time.Second
	}
	if config.MaxReconnects == 0 {
		config.MaxReconnects = 60
	}
	if config.DrainTimeout <= 0 {
		config.DrainTimeout = 5 * time.Second
	}
	if config.MaxPayloadSize < 0 {
		return nil, fmt.Errorf("%w: maximum payload size cannot be negative", ErrInvalidConfig)
	}

	options := []natsgo.Option{
		natsgo.Name(config.Name),
		natsgo.Timeout(config.ConnectTimeout),
		natsgo.ReconnectWait(config.ReconnectWait),
		natsgo.MaxReconnects(config.MaxReconnects),
		natsgo.RetryOnFailedConnect(true),
		natsgo.DrainTimeout(config.DrainTimeout),
	}

	conn, err := natsgo.Connect(strings.Join(servers, ","), options...)
	if err != nil {
		return nil, fmt.Errorf("nats: connect: %w", err)
	}

	js, err := jetstream.New(conn)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("nats: initialize JetStream: %w", err)
	}

	return &Client{
		conn:           conn,
		jetstream:      js,
		maxPayloadSize: config.MaxPayloadSize,
	}, nil
}

// Connected reports whether the underlying NATS connection is connected.
func (c *Client) Connected() bool {
	return c != nil && c.conn != nil && c.conn.IsConnected()
}

// Ping verifies that the NATS server responds to a flush request.
func (c *Client) Ping(ctx context.Context) error {
	if c == nil || c.conn == nil || c.conn.IsClosed() {
		return ErrClientClosed
	}
	if ctx == nil {
		return fmt.Errorf("%w: context is required", ErrInvalidConfig)
	}
	if err := c.conn.FlushWithContext(ctx); err != nil {
		return fmt.Errorf("nats: ping: %w", err)
	}
	return nil
}

// JetStream returns the JetStream API context.
func (c *Client) JetStream() (jetstream.JetStream, error) {
	if c == nil || c.conn == nil || c.conn.IsClosed() {
		return nil, ErrClientClosed
	}
	return c.jetstream, nil
}

// CheckJetStream verifies that JetStream is enabled and available to this account.
func (c *Client) CheckJetStream(ctx context.Context) error {
	if ctx == nil {
		return fmt.Errorf("%w: context is required", ErrInvalidConfig)
	}
	js, err := c.JetStream()
	if err != nil {
		return err
	}
	if _, err := js.AccountInfo(ctx); err != nil {
		return fmt.Errorf("nats: JetStream readiness check: %w", err)
	}
	return nil
}

// Close drains the connection using the configured drain timeout.
func (c *Client) Close() error {
	if c == nil || c.conn == nil {
		return nil
	}

	var closeErr error
	c.closeOnce.Do(func() {
		if c.conn.IsClosed() {
			return
		}
		closeErr = c.conn.Drain()
		if closeErr != nil {
			c.conn.Close()
		}
	})
	return closeErr
}
