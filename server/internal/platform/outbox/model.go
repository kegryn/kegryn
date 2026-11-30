package outbox

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	nats "github.com/kegryn/kegryn/server/internal/integrations/nats"
)

var (
	ErrUnavailable  = errors.New("outbox: service is unavailable")
	ErrInvalidEvent = errors.New("outbox: invalid event")
)

type Event struct {
	Subject       string
	AggregateType string
	AggregateID   uuid.UUID
	Payload       json.RawMessage
	Headers       json.RawMessage
}

func (e Event) Validate() error {
	if err := nats.ValidateSubject(e.Subject); err != nil {
		return fmt.Errorf("%w: invalid subject: %v", ErrInvalidEvent, err)
	}
	if strings.TrimSpace(e.AggregateType) == "" {
		return fmt.Errorf("%w: aggregate type is required", ErrInvalidEvent)
	}
	if e.AggregateID == uuid.Nil {
		return fmt.Errorf("%w: aggregate ID is required", ErrInvalidEvent)
	}
	if !isJSONObject(e.Payload) {
		return fmt.Errorf("%w: payload must be a JSON object", ErrInvalidEvent)
	}
	if len(e.Headers) > 0 && !isJSONObject(e.Headers) {
		return fmt.Errorf("%w: headers must be a JSON object", ErrInvalidEvent)
	}
	return nil
}

func isJSONObject(value []byte) bool {
	if len(value) == 0 {
		return false
	}

	var object map[string]json.RawMessage
	if err := json.Unmarshal(value, &object); err != nil {
		return false
	}

	return object != nil
}
