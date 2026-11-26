package nats

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/nats-io/nats.go/jetstream"
)

var ErrInvalidStreamConfig = errors.New("nats: invalid stream configuration")

// CreateStream explicitly creates a JetStream stream.
// Stream provisioning is intentionally not part of connection startup.
func (c *Client) CreateStream(ctx context.Context, config jetstream.StreamConfig) (jetstream.Stream, error) {
	js, err := c.JetStream()
	if err != nil {
		return nil, err
	}
	if ctx == nil {
		return nil, fmt.Errorf("%w: context is required", ErrInvalidStreamConfig)
	}
	if strings.TrimSpace(config.Name) == "" {
		return nil, fmt.Errorf("%w: stream name is required", ErrInvalidStreamConfig)
	}
	if len(config.Subjects) == 0 {
		return nil, fmt.Errorf("%w: at least one subject is required", ErrInvalidStreamConfig)
	}
	for _, subject := range config.Subjects {
		if err := ValidateSubject(subject); err != nil {
			return nil, fmt.Errorf("%w: stream subject: %v", ErrInvalidStreamConfig, err)
		}
	}

	stream, err := js.CreateStream(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("nats: create stream %q: %w", config.Name, err)
	}
	return stream, nil
}

// GetStream retrieves an existing stream without changing its configuration.
func (c *Client) GetStream(ctx context.Context, name string) (jetstream.Stream, error) {
	js, err := c.JetStream()
	if err != nil {
		return nil, err
	}
	if ctx == nil || strings.TrimSpace(name) == "" {
		return nil, fmt.Errorf("%w: context and stream name are required", ErrInvalidStreamConfig)
	}

	stream, err := js.Stream(ctx, name)
	if err != nil {
		return nil, fmt.Errorf("nats: get stream %q: %w", name, err)
	}
	return stream, nil
}
