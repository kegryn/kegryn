package outbox

import (
	"context"
	"encoding/json"
	"fmt"

	natsgo "github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

func publishEvent(
	ctx context.Context,
	js jetstream.JetStream,
	payload []byte,
	headersJSON []byte,
	subject string,
	messageID string,
) error {
	headers, err := decodeHeaders(headersJSON)
	if err != nil {
		return err
	}

	message := &natsgo.Msg{
		Subject: subject,
		Header:  headers,
		Data:    payload,
	}
	if _, err := js.PublishMsg(ctx, message, jetstream.WithMsgID(messageID)); err != nil {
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
