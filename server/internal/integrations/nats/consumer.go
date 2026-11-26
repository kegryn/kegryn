package nats

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/nats-io/nats.go/jetstream"
)

var ErrInvalidConsumerConfig = errors.New("nats: invalid consumer configuration")

// CreateDurableConsumer explicitly creates a durable pull consumer.
// The caller owns message fetching and acknowledgement policy decisions.
func (c *Client) CreateDurableConsumer(
	ctx context.Context,
	streamName string,
	config jetstream.ConsumerConfig,
) (jetstream.Consumer, error) {
	if ctx == nil || ctx.Err() != nil || strings.TrimSpace(streamName) == "" {
		return nil, fmt.Errorf("%w: valid context and stream name are required", ErrInvalidConsumerConfig)
	}
	if strings.TrimSpace(config.Durable) == "" {
		return nil, fmt.Errorf("%w: durable name is required", ErrInvalidConsumerConfig)
	}
	if config.AckPolicy != jetstream.AckExplicitPolicy {
		return nil, fmt.Errorf("%w: durable consumers must use explicit acknowledgements", ErrInvalidConsumerConfig)
	}

	stream, err := c.GetStream(ctx, streamName)
	if err != nil {
		return nil, err
	}
	consumer, err := stream.CreateConsumer(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("nats: create durable consumer %q on stream %q: %w", config.Durable, streamName, err)
	}
	return consumer, nil
}
