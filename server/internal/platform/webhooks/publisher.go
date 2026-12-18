package webhooks

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/platform/email"
)

func (r *Repository) publishDisablement(
	ctx context.Context,
	tx pgx.Tx,
	row sqlc.MarkWebhookDeliveryFailedRow,
	autoDisableAfter int32,
) error {
	if row.ConsecutiveFailures != autoDisableAfter || row.DisabledReason == nil ||
		*row.DisabledReason != "failure_threshold" {
		return nil
	}
	// Endpoint URLs can contain secrets. Only send the opaque ID.
	recipients, err := sqlc.New(tx).ListEmailRecipients(ctx, sqlc.ListEmailRecipientsParams{
		OrganizationID: row.OrganizationID,
		OwnerOnly:      true,
	})
	if err != nil {
		return err
	}

	for _, recipient := range recipients {
		if _, err := r.emails.QueueTx(ctx, tx, email.Request{
			To:       recipient.Email,
			Subject:  "Your Kegryn webhook was disabled",
			Template: email.TemplateWebhookDisabled,
			Data: email.Data{
				Organization: recipient.Organization,
				EndpointName: row.EndpointID.String(),
				DisabledAt:   &row.DisabledAt.Time,
				Reason:       "Repeated delivery failures",
				WebhookURL:   r.emails.ConsoleURL(),
			},
		}); err != nil {
			return err
		}
	}
	return nil
}
