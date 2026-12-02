package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	natsgo "github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	natsclient "github.com/kegryn/kegryn/server/internal/integrations/nats"
)

// MessagePublisher is implemented by the NATS JetStream publisher.
type MessagePublisher interface {
	Publish(context.Context, string, []byte, natsgo.Header, string) (*jetstream.PubAck, error)
}

func publishEvent(ctx context.Context, publisher MessagePublisher, eventPayload []byte, headersJSON []byte, subject, messageID string) error {
	if publisher == nil {
		return natsclient.ErrClientClosed
	}
	headers, err := decodeHeaders(headersJSON)
	if err != nil {
		return err
	}
	if _, err := publisher.Publish(ctx, subject, eventPayload, headers, messageID); err != nil {
		return fmt.Errorf("outbox: publish event %s: %w", messageID, err)
	}
	return nil
}

func decodeHeaders(raw []byte) (natsgo.Header, error) {
	headers := make(natsgo.Header)
	if len(raw) == 0 {
		return headers, nil
	}
	var values map[string][]string
	if err := json.Unmarshal(raw, &values); err != nil {
		return nil, fmt.Errorf("%w: invalid persisted headers: %v", ErrInvalidEvent, err)
	}
	for key, entries := range values {
		if key == "" {
			return nil, fmt.Errorf("%w: empty header name", ErrInvalidEvent)
		}
		for _, value := range entries {
			if !validHeaderValue(value) {
				return nil, fmt.Errorf("%w: invalid value for header %q", ErrInvalidEvent, key)
			}
			headers.Add(key, value)
		}
	}
	return headers, nil
}

func validHeaderValue(value string) bool {
	for _, r := range value {
		if r == '\r' || r == '\n' {
			return false
		}
	}
	return true
}

var _ = errors.Is
var _ = http.CanonicalHeaderKey
