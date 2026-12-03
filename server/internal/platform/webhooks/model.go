package webhooks

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	ErrUnavailable      = errors.New("webhooks: service is unavailable")
	ErrInvalidEndpoint  = errors.New("webhooks: invalid endpoint")
	ErrInvalidEvent     = errors.New("webhooks: invalid event")
	ErrLeaseLost        = errors.New("webhooks: delivery lease is no longer owned")
	ErrDeliveryStatus   = errors.New("webhooks: endpoint returned an unsuccessful status")
	ErrSecretDecryption = errors.New("webhooks: signing secret could not be decrypted")
)

const (
	MaxResponseBodyBytes = 16 * 1024
	SignatureHeader      = "X-Kegryn-Signature"
	EventIDHeader        = "X-Kegryn-Event-ID"
	DeliveryIDHeader     = "X-Kegryn-Delivery-ID"
	TimestampHeader      = "X-Kegryn-Timestamp"
)

type EndpointInput struct {
	TenantID         uuid.UUID
	Name             string
	URL              string
	SigningSecret    []byte
	SecretKeyVersion int32
	SubscribedEvents []string
}

func (e EndpointInput) Validate() error {
	if e.TenantID == uuid.Nil {
		return fmt.Errorf("%w: tenant ID is required", ErrInvalidEndpoint)
	}
	if strings.TrimSpace(e.Name) == "" {
		return fmt.Errorf("%w: name is required", ErrInvalidEndpoint)
	}
	if err := ValidateEndpointURL(e.URL); err != nil {
		return err
	}
	if len(e.SigningSecret) < 32 {
		return fmt.Errorf("%w: signing secret must contain at least 32 bytes", ErrInvalidEndpoint)
	}
	if e.SecretKeyVersion < 1 {
		return fmt.Errorf("%w: secret key version must be positive", ErrInvalidEndpoint)
	}
	if err := validateSubscriptions(e.SubscribedEvents); err != nil {
		return err
	}
	return nil
}

type EventSnapshot struct {
	SourceEventID uuid.UUID
	TenantID      uuid.UUID
	EventType     string
	ObjectType    string
	ObjectID      uuid.UUID
	Payload       json.RawMessage
	OccurredAt    time.Time
}

func (e EventSnapshot) Validate() error {
	if e.SourceEventID == uuid.Nil || e.TenantID == uuid.Nil || e.ObjectID == uuid.Nil {
		return fmt.Errorf("%w: source event, tenant, and object IDs are required", ErrInvalidEvent)
	}
	if !validEventName(e.EventType) || !validEventName(e.ObjectType) {
		return fmt.Errorf("%w: event and object types must be lowercase dotted identifiers", ErrInvalidEvent)
	}
	var object map[string]json.RawMessage
	if len(e.Payload) == 0 || json.Unmarshal(e.Payload, &object) != nil || object == nil {
		return fmt.Errorf("%w: payload must be a JSON object", ErrInvalidEvent)
	}
	if e.OccurredAt.IsZero() {
		return fmt.Errorf("%w: occurrence time is required", ErrInvalidEvent)
	}
	return nil
}

func validateSubscriptions(events []string) error {
	if len(events) == 0 {
		return fmt.Errorf("%w: at least one subscribed event is required", ErrInvalidEndpoint)
	}
	seen := make(map[string]struct{}, len(events))
	for _, event := range events {
		if !validEventName(event) {
			return fmt.Errorf("%w: invalid subscribed event %q", ErrInvalidEndpoint, event)
		}
		if _, exists := seen[event]; exists {
			return fmt.Errorf("%w: duplicate subscribed event %q", ErrInvalidEndpoint, event)
		}
		seen[event] = struct{}{}
	}
	return nil
}
