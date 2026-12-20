package nats

import (
	"context"
	"fmt"
	"strings"

	"github.com/kegryn/kegryn/server/internal/observability"
	natsgo "github.com/nats-io/nats.go"
	natsjs "github.com/nats-io/nats.go/jetstream"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

const MaxMessageSize = 64 * 1024

func (c *Client) Publish(ctx context.Context, subject string, payload []byte) error {
	return c.PublishWithOptions(ctx, subject, payload, nil, "")
}

func (c *Client) PublishWithOptions(
	ctx context.Context,
	subject string,
	payload []byte,
	headers map[string]string,
	messageID string,
) error {
	if err := c.validatePublish(ctx, subject, payload); err != nil {
		return err
	}

	msg := natsgo.NewMsg(subject)
	msg.Data = payload
	for key, value := range headers {
		key = strings.TrimSpace(key)
		if key != "" {
			msg.Header.Set(key, value)
		}
	}

	ctx, end := observability.Begin(ctx, "nats", "publish", trace.SpanKindProducer)
	carrier := propagation.MapCarrier{}
	propagation.TraceContext{}.Inject(ctx, carrier)
	for key, value := range carrier {
		msg.Header.Set(key, value)
	}

	var opts []natsjs.PublishOpt
	if messageID = strings.TrimSpace(messageID); messageID != "" {
		opts = append(opts, natsjs.WithMsgID(messageID))
	}

	_, err := c.jetStream.PublishMsg(ctx, msg, opts...)
	end(err)
	if err != nil {
		return fmt.Errorf("publish NATS message to %q: %w", subject, err)
	}

	return nil
}

func (c *Client) validatePublish(ctx context.Context, subject string, payload []byte) error {
	if err := c.validate(); err != nil {
		return err
	}
	if ctx == nil {
		return fmt.Errorf("NATS context is required")
	}
	if subject = strings.TrimSpace(subject); subject == "" {
		return fmt.Errorf("NATS subject is required")
	}
	if len(payload) > MaxMessageSize {
		return fmt.Errorf("NATS message payload is %d bytes; maximum is %d", len(payload), MaxMessageSize)
	}

	return nil
}
