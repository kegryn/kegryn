// Package valkey provides Kegryn's Valkey client integration.
package valkey

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	valkeygo "github.com/valkey-io/valkey-go"
	"github.com/valkey-io/valkey-go/valkeycompat"
)

var (
	ErrInvalidConfig = errors.New("valkey: invalid client configuration")
	ErrClientClosed  = errors.New("valkey: client is closed")
)

const (
	defaultAddress     = "valkey:6379"
	defaultDialTimeout = 5 * time.Second
)

// Config defines connection settings for the private Valkey deployment.
type Config struct {
	Address     string
	Username    string
	Password    string
	Database    int
	ClientName  string
	DialTimeout time.Duration
}

// DefaultConfig returns the default settings for the Compose Valkey service.
func DefaultConfig() Config {
	return Config{
		Address:     defaultAddress,
		DialTimeout: defaultDialTimeout,
	}
}

// Client owns the connection to Valkey.
type Client struct {
	client valkeygo.Client
	compat *valkeycompat.Compat
}

// NewClient creates a client for a standalone Valkey instance.
func NewClient(config Config) (*Client, error) {
	address := strings.TrimSpace(config.Address)
	if address == "" {
		return nil, fmt.Errorf("%w: address is required", ErrInvalidConfig)
	}
	if config.Database < 0 {
		return nil, fmt.Errorf("%w: database index cannot be negative", ErrInvalidConfig)
	}
	if config.DialTimeout < 0 {
		return nil, fmt.Errorf("%w: dial timeout cannot be negative", ErrInvalidConfig)
	}
	if config.DialTimeout == 0 {
		config.DialTimeout = defaultDialTimeout
	}

	client, err := valkeygo.NewClient(valkeygo.ClientOption{
		InitAddress:       []string{address},
		Username:          config.Username,
		Password:          config.Password,
		SelectDB:          config.Database,
		ClientName:        config.ClientName,
		Dialer:            net.Dialer{Timeout: config.DialTimeout},
		ForceSingleClient: true,
		DisableCache:      true,
	})
	if err != nil {
		return nil, fmt.Errorf("valkey: create client: %w", err)
	}

	adapter, ok := valkeycompat.NewAdapter(client).(*valkeycompat.Compat)
	if !ok {
		client.Close()
		return nil, fmt.Errorf("valkey: initialize compatibility adapter")
	}
	return &Client{client: client, compat: adapter}, nil
}

// New creates a Valkey client and verifies connectivity before returning it.
func New(ctx context.Context, config Config) (*Client, error) {
	if ctx == nil {
		return nil, fmt.Errorf("%w: context is required", ErrInvalidConfig)
	}
	client, err := NewClient(config)
	if err != nil {
		return nil, err
	}
	if err := client.Ping(ctx); err != nil {
		client.Close()
		return nil, err
	}
	return client, nil
}

func (c *Client) validate() error {
	if c == nil || c.client == nil {
		return ErrClientClosed
	}
	return nil
}

// Native returns the underlying valkey-go client for commands not covered by
// the integration's small cache API.
func (c *Client) Native() valkeygo.Client {
	if c == nil {
		return nil
	}
	return c.client
}

// Ping verifies that Valkey is reachable.
func (c *Client) Ping(ctx context.Context) error {
	if c == nil || c.client == nil {
		return ErrClientClosed
	}
	if ctx == nil {
		return fmt.Errorf("%w: context is required", ErrInvalidConfig)
	}
	if err := c.client.Do(ctx, c.client.B().Ping().Build()).Error(); err != nil {
		return fmt.Errorf("valkey: ping: %w", err)
	}
	return nil
}

// Close closes the Valkey client and releases its resources.
func (c *Client) Close() error {
	if c == nil || c.client == nil {
		return nil
	}
	c.client.Close()
	c.client = nil
	c.compat = nil
	return nil
}
