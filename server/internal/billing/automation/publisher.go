package automation

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/platform/email"
)

// The existing transactional outbox delivers these events to organization webhooks.
func Notify(ctx context.Context, q *sqlc.Queries, org uuid.UUID, subject string, amount int64) error {
	payload, err := json.Marshal(
		map[string]any{"organization_id": org, "occurred_at": time.Now().UTC(), "amount_micros": amount},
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

func publishRechargeFailure(
	ctx context.Context,
	tx pgx.Tx,
	r sqlc.BillingRecharge,
	status string,
	emails *email.Service,
) error {
	if emails == nil {
		return nil
	}
	subject, template := "Automatic recharge is suspended", email.TemplateRechargeSuspended
	if status == "failed" {
		subject, template = "Automatic recharge failed", email.TemplateRechargeFailed
	}
	recipients, err := sqlc.New(tx).ListEmailRecipients(ctx, sqlc.ListEmailRecipientsParams{
		OrganizationID: r.OrganizationID,
		OwnerOnly:      true,
	})
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	for _, recipient := range recipients {
		if _, err := emails.QueueTx(ctx, tx, email.Request{
			To:       recipient.Email,
			Subject:  subject,
			Template: template,
			Data: email.Data{
				Organization: recipient.Organization,
				DetectedAt:   &now,
				AmountMicros: &r.AmountMicros,
				ConsoleURL:   emails.ConsoleURL(),
			},
		}); err != nil {
			return err
		}
	}
	return nil
}
