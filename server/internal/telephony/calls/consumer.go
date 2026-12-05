package calls

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	opensipsintegration "github.com/kegryn/kegryn/server/internal/integrations/opensips"
)

type Consumer struct {
	service *Service
}

func NewConsumer(service *Service) *Consumer {
	if service == nil {
		panic("calls: service is required")
	}
	return &Consumer{service: service}
}

func (c *Consumer) HandleOpenSIPSEvent(ctx context.Context, event opensipsintegration.Event) error {
	callID, err := uuid.Parse(event.Params["call_id"])
	if err != nil {
		return fmt.Errorf("parse OpenSIPS call ID: %w", err)
	}

	var eventType LifecycleEventType
	switch event.Params["state"] {
	case "ringing":
		eventType = LifecycleRinging
	case "answered":
		eventType = LifecycleAnswered
	case "completed":
		eventType = LifecycleCompleted
	case "failed":
		eventType = LifecycleFailed
	default:
		return nil
	}

	var reason *string
	if value := strings.TrimSpace(event.Params["reason"]); value != "" {
		reason = &value
	} else if status := strings.TrimSpace(event.Params["status"]); status != "" && eventType == LifecycleFailed {
		reason = &status
	}

	if err := c.service.ObserveLifecycle(ctx, LifecycleEvent{
		CallID:       callID,
		SIPCallID:    event.Params["sip_call_id"],
		Type:         eventType,
		OccurredAt:   event.Timestamp,
		HangupReason: reason,
	}); err != nil {
		return fmt.Errorf("apply OpenSIPS lifecycle event: %w", err)
	}
	return nil
}
