package calls

import (
	"context"
	"strings"

	"github.com/google/uuid"
	opensipsintegration "github.com/leamout/leamout/server/internal/integrations/opensips"
	"fmt"

	"github.com/leamout/leamout/server/internal/runtime/calling"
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

func (c *Consumer) HandleInbound(
	ctx context.Context,
	event calling.InboundEvent,
) error {
	_, err := c.service.AdmitInbound(ctx, InboundAdmissionRequest{
		ChannelID:           event.ChannelID,
		SIPCallID:           event.SIPCallID,
		OrganizationID:      event.OrganizationID,
		PhoneNumberID:       event.PhoneNumberID,
		TrunkID:             event.TrunkID,
		FromURI:             event.FromURI,
		ToURI:               event.ToURI,
		OccurredAt:          event.OccurredAt,
	})
	if err != nil {
		return fmt.Errorf("admit inbound call: %w", err)
	}
	return nil
}

func (c *Consumer) HandleLifecycle(
	ctx context.Context,
	event calling.LifecycleEvent,
) error {
	if err := c.service.ObserveLifecycle(ctx, LifecycleEvent{
		CallID:       event.CallID,
		ChannelID:    event.ChannelID,
		SIPCallID:    event.SIPCallID,
		Type:         LifecycleEventType(event.Type),
		OccurredAt:   event.OccurredAt,
		HangupReason: event.HangupReason,
	}); err != nil {
		return fmt.Errorf("handle call lifecycle event: %w", err)
	}
	return nil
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
