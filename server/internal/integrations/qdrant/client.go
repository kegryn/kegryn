package qdrant

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"time"

	sdk "github.com/qdrant/go-client/qdrant"
)

type Config struct {
	Address    string
	APIKey     string
	UseTLS     bool
	Collection string
	Dimensions uint64
}

type Client struct {
	sdk        *sdk.Client
	collection string
	dimensions uint64
}

func New(config Config) (*Client, error) {
	host, portText, err := net.SplitHostPort(config.Address)
	port, portErr := strconv.Atoi(portText)
	if err != nil || portErr != nil || host == "" || port < 1 || port > 65535 {
		return nil, fmt.Errorf("Qdrant address must be a host and gRPC port")
	}
	if config.Collection == "" || config.Dimensions == 0 {
		return nil, fmt.Errorf("Qdrant collection and vector dimensions are required")
	}

	client, err := sdk.NewClient(&sdk.Config{
		Host:                host,
		Port:                port,
		APIKey:              config.APIKey,
		UseTLS:              config.UseTLS,
		PoolSize:            1,
		KeepAliveTime:       -1,
		VersionCheckTimeout: 3 * time.Second,
	})
	if err != nil {
		return nil, fmt.Errorf("create Qdrant client: %w", err)
	}
	return &Client{sdk: client, collection: config.Collection, dimensions: config.Dimensions}, nil
}

func (c *Client) Close() error {
	return c.sdk.Close()
}

func (c *Client) HealthCheck(ctx context.Context) error {
	_, err := c.sdk.HealthCheck(ctx)
	return err
}
