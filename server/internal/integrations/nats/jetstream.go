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
	if err := validateStreamConfig(ctx, config); err != nil {
		return nil, err
	}

	stream, err := js.CreateStream(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("nats: create stream %q: %w", config.Name, err)
	}
	return stream, nil
}

// CreateOrUpdateStream explicitly provisions a stream and reconciles its config.
// Call this only from an application-controlled provisioning step.
func (c *Client) CreateOrUpdateStream(ctx context.Context, config jetstream.StreamConfig) (jetstream.Stream, error) {
	js, err := c.JetStream()
	if err != nil {
		return nil, err
	}
	if err := validateStreamConfig(ctx, config); err != nil {
		return nil, err
	}

	stream, err := js.CreateOrUpdateStream(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("nats: provision stream %q: %w", config.Name, err)
	}
	return stream, nil
}

// GetStream retrieves an existing stream without changing its configuration.
func (c *Client) GetStream(ctx context.Context, name string) (jetstream.Stream, error) {
	js, err := c.JetStream()
	if err != nil {
		return nil, err
	}
	if ctx == nil || ctx.Err() != nil || strings.TrimSpace(name) == "" {
		return nil, fmt.Errorf("%w: valid context and stream name are required", ErrInvalidStreamConfig)
	}

	stream, err := js.Stream(ctx, name)
	if err != nil {
		return nil, fmt.Errorf("nats: get stream %q: %w", name, err)
	}
	return stream, nil
}

func validateStreamConfig(ctx context.Context, config jetstream.StreamConfig) error {
	if ctx == nil || ctx.Err() != nil {
		return fmt.Errorf("%w: valid context is required", ErrInvalidStreamConfig)
	}
	if strings.TrimSpace(config.Name) == "" {
		return fmt.Errorf("%w: stream name is required", ErrInvalidStreamConfig)
	}
	if len(config.Subjects) == 0 {
		return fmt.Errorf("%w: at least one subject is required", ErrInvalidStreamConfig)
	}
	for _, subject := range config.Subjects {
		if err := ValidateSubject(subject); err != nil {
			return fmt.Errorf("%w: stream subject: %v", ErrInvalidStreamConfig, err)
		}
	}
	return nil
}
