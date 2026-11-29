package outbox

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

var (
	ErrUnavailable    = errors.New("outbox: service is unavailable")
	ErrInvalidEvent   = errors.New("outbox: invalid event")
	ErrLeaseLost      = errors.New("outbox: event lease is no longer owned")
)

type Event struct {
	Subject       string
	AggregateType string
	AggregateID   uuid.UUID
	Payload       json.RawMessage
	Headers       json.RawMessage
}

func (e Event) Validate() error {
	if strings.TrimSpace(e.Subject) == "" {
		return fmt.Errorf("%w: subject is required", ErrInvalidEvent)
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
