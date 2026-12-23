package webhooks

import "github.com/kegryn/kegryn/server/internal/billing/subscriptions"

type PaddleEvent struct {
	ID   string             `json:"event_id"   minLength:"1"`
	Type string             `json:"event_type" minLength:"1"`
	Data subscriptions.Data `json:"data"`
}

// Event is the existing name for a Paddle webhook event.
type Event = PaddleEvent
