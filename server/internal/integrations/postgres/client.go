// Package postgres provides Kegryn's PostgreSQL connection-pool integration.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrInvalidConfig = errors.New("postgres: invalid client configuration")
	ErrClientClosed  = errors.New("postgres: client is closed")
)

const (
	defaultMaxConnections int32 = 20
	defaultMinConnections int32 = 2
)

// Config defines the connection settings for PostgreSQL.
type Config struct {
	URL               string
	MaxConnections    int32
	MinConnections    int32
	MaxLifetime       time.Duration
	MaxIdleTime       time.Duration
	HealthCheckPeriod time.Duration
}

// DefaultConfig returns the default PostgreSQL connection-pool settings.
func DefaultConfig(url string) Config {
	return Config{
		URL:               strings.TrimSpace(url),
		MaxConnections:    defaultMaxConnections,
		MinConnections:    defaultMinConnections,
		MaxLifetime:       time.Hour,
		MaxIdleTime:       30 * time.Minute,
		HealthCheckPeriod: time.Minute,
	}
}

// Client owns the PostgreSQL connection pool.
type Client struct {
	pool *pgxpool.Pool
}

// New creates a connection pool and verifies that PostgreSQL is reachable.
func New(ctx context.Context, config Config) (*Client, error) {
	if ctx == nil {
		return nil, fmt.Errorf("%w: context is required", ErrInvalidConfig)
	}

	config.URL = strings.TrimSpace(config.URL)
	if config.URL == "" {
		return nil, fmt.Errorf("%w: database URL is required", ErrInvalidConfig)
	}
	if config.MaxConnections <= 0 {
		config.MaxConnections = defaultMaxConnections
	}
	if config.MinConnections < 0 {
		return nil, fmt.Errorf("%w: minimum connections cannot be negative", ErrInvalidConfig)
	}
	if config.MinConnections == 0 {
		config.MinConnections = defaultMinConnections
	}
	if config.MinConnections > config.MaxConnections {
		return nil, fmt.Errorf("%w: minimum connections exceed maximum connections", ErrInvalidConfig)
	}
	if config.MaxLifetime <= 0 {
		config.MaxLifetime = time.Hour
	}
	if config.MaxIdleTime <= 0 {
		config.MaxIdleTime = 30 * time.Minute
	}
	if config.HealthCheckPeriod <= 0 {
		config.HealthCheckPeriod = time.Minute
	}

	poolConfig, err := pgxpool.ParseConfig(config.URL)
	if err != nil {
		return nil, fmt.Errorf("%w: parse database URL: %v", ErrInvalidConfig, err)
	}

	poolConfig.MaxConns = config.MaxConnections
	poolConfig.MinConns = config.MinConnections
	poolConfig.MaxConnLifetime = config.MaxLifetime
	poolConfig.MaxConnIdleTime = config.MaxIdleTime
	poolConfig.HealthCheckPeriod = config.HealthCheckPeriod

	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, fmt.Errorf("postgres: create connection pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("postgres: ping database: %w", err)
	}

	return &Client{pool: pool}, nil
}

// Pool returns the underlying pool for repository-level database operations.
func (c *Client) Pool() *pgxpool.Pool {
	if c == nil {
		return nil
	}
	return c.pool
}

// Ping verifies that PostgreSQL is reachable.
func (c *Client) Ping(ctx context.Context) error {
	if c == nil || c.pool == nil {
		return ErrClientClosed
	}
	if ctx == nil {
		return fmt.Errorf("%w: context is required", ErrInvalidConfig)
	}
	return c.pool.Ping(ctx)
}

// Close closes the connection pool and releases its resources.
func (c *Client) Close() {
	if c == nil || c.pool == nil {
		return
	}
	c.pool.Close()
}
