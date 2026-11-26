package nats

import (
	"context"
	"errors"
	"fmt"
	"strings"

	natsgo "github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

var ErrInvalidMessage = errors.New("nats: invalid publish message")

// Publisher publishes acknowledged messages to JetStream.
type Publisher struct {
	js             jetstream.JetStream
	maxPayloadSize int
}

// NewPublisher creates a publisher backed by the client's JetStream context.
func (c *Client) NewPublisher() (*Publisher, error) {
	js, err := c.JetStream()
	if err != nil {
		return nil, err
	}
	return &Publisher{
		js:             js,
		maxPayloadSize: c.maxPayloadSize,
	}, nil
}

// Publish publishes a message and waits for its JetStream acknowledgement.
// messageID is optional; when provided, JetStream uses it for deduplication
// within the stream's configured duplicate window.
func (p *Publisher) Publish(
	ctx context.Context,
	subject string,
	payload []byte,
	headers natsgo.Header,
	messageID string,
) (*jetstream.PubAck, error) {
	if p == nil || p.js == nil {
		return nil, ErrClientClosed
	}
	if ctx == nil || ctx.Err() != nil {
		return nil, fmt.Errorf("%w: valid context is required", ErrInvalidMessage)
	}
	if strings.TrimSpace(subject) == "" || len(payload) == 0 {
		return nil, fmt.Errorf("%w: subject and payload are required", ErrInvalidMessage)
	}
	if err := ValidateSubject(subject); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidMessage, err)
	}
	if p.maxPayloadSize > 0 && len(payload) > p.maxPayloadSize {
		return nil, fmt.Errorf(
			"%w: payload size %d exceeds configured maximum %d",
			ErrInvalidMessage,
			len(payload),
			p.maxPayloadSize,
		)
	}

	message := &natsgo.Msg{
		Subject: subject,
		Header:  headers,
		Data:    payload,
	}
	options := make([]jetstream.PublishOpt, 0, 1)
	if messageID != "" {
		options = append(options, jetstream.WithMsgID(messageID))
	}

	ack, err := p.js.PublishMsg(ctx, message, options...)
	if err != nil {
		return nil, fmt.Errorf("nats: publish to %q: %w", subject, err)
	}
	return ack, nil
}
