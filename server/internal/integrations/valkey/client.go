// Package valkey provides Kegryn's shared Valkey integration.
package valkey

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/valkey-io/valkey-go"
	"github.com/valkey-io/valkey-go/valkeycompat"
)

type Config struct {
	Address     string
	Username    string
	Password    string
	Database    int
	ClientName  string
	DialTimeout time.Duration
}

type Client struct {
	client valkey.Client
	compat valkeycompat.Cmdable
}

func DefaultConfig(address string) Config {
	return Config{
		Address:     strings.TrimSpace(address),
		DialTimeout: 5 * time.Second,
	}
}

func New(ctx context.Context, cfg Config) (*Client, error) {
	if ctx == nil {
		return nil, fmt.Errorf("valkey context is required")
	}
	if strings.TrimSpace(cfg.Address) == "" {
		return nil, fmt.Errorf("valkey address is required")
	}
	if cfg.Database < 0 {
		return nil, fmt.Errorf("valkey database cannot be negative")
	}
	if cfg.DialTimeout <= 0 {
		cfg.DialTimeout = 5 * time.Second
	}

	native, err := valkey.NewClient(valkey.ClientOption{
		InitAddress:       []string{strings.TrimSpace(cfg.Address)},
		Username:          cfg.Username,
		Password:          cfg.Password,
		SelectDB:          cfg.Database,
		ClientName:        cfg.ClientName,
		Dialer:            net.Dialer{Timeout: cfg.DialTimeout},
		ForceSingleClient: true,
		DisableCache:      true,
	})
	if err != nil {
		return nil, fmt.Errorf("create Valkey client: %w", err)
	}

	client := &Client{
		client: native,
		compat: valkeycompat.NewAdapter(native),
	}
	if err := client.Ping(ctx); err != nil {
		client.Close()
		return nil, fmt.Errorf("connect to Valkey: %w", err)
	}
	return client, nil
}

func (c *Client) Ping(ctx context.Context) error {
	if err := c.validate(); err != nil {
		return err
	}
	if ctx == nil {
		return fmt.Errorf("valkey context is required")
	}
	return c.compat.Ping(ctx).Err()
}

func (c *Client) Close() error {
	if c == nil || c.client == nil {
		return nil
	}
	c.client.Close()
	return nil
}

func (c *Client) Native() valkey.Client {
	if c == nil {
		return nil
	}
	return c.client
}

func (c *Client) GetJSON(ctx context.Context, key string, dst any) error {
	if dst == nil {
		return fmt.Errorf("Valkey destination is nil")
	}
	value, err := c.Get(ctx, key)
	if err != nil {
		return err
	}
	if err := json.Unmarshal([]byte(value), dst); err != nil {
		return fmt.Errorf("decode Valkey value: %w", err)
	}
	return nil
}

func (c *Client) SetJSON(ctx context.Context, key string, value any, ttl time.Duration) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("encode Valkey value: %w", err)
	}
	return c.Set(ctx, key, encoded, ttl)
}

func (c *Client) validate() error {
	if c == nil || c.client == nil || c.compat == nil {
		return fmt.Errorf("Valkey client is closed")
	}
	return nil
}

func (c *Client) validateKey(key string) error {
	if err := c.validate(); err != nil {
		return err
	}
	if strings.TrimSpace(key) == "" {
		return fmt.Errorf("Valkey key is required")
	}
	return nil
}
