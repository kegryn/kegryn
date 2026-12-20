package automation

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

// The existing transactional outbox delivers these events to organization webhooks.
func Notify(ctx context.Context, q *sqlc.Queries, org uuid.UUID, subject string, amount int64) error {
	payload, err := json.Marshal(
		map[string]any{
			"organization_id": org,
			"occurred_at":     time.Now().UTC(),
			"amount_micros":   amount,
		},
	)
	if err != nil {
		return err
	}
	headers, err := json.Marshal(map[string]string{"organization_id": org.String()})
	if err != nil {
		return err
	}
	_, err = q.InsertOutboxEvent(ctx, sqlc.InsertOutboxEventParams{
		Subject:       "billing.wallet." + subject,
		AggregateType: "billing_wallet",
		AggregateID:   org,
		Payload:       payload,
		Headers:       headers,
	})
	return err
}
