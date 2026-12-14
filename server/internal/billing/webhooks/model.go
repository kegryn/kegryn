package webhooks

import (
	"github.com/kegryn/kegryn/server/internal/billing/subscriptions"
)

type Event struct {
	ID   string             `json:"event_id"`
	Type string             `json:"event_type"`
	Data subscriptions.Data `json:"data"`
}
