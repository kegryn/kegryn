package subscriptions

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/platform/email"
)

func publishPaymentFailure(ctx context.Context, tx pgx.Tx, org uuid.UUID, emails *email.Service) error {
	if emails == nil {
		return nil
	}
	recipients, err := sqlc.New(tx).ListEmailRecipients(ctx, sqlc.ListEmailRecipientsParams{
		OrganizationID: org,
		OwnerOnly:      true,
	})
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	for _, recipient := range recipients {
		if _, err := emails.QueueTx(ctx, tx, email.Request{
			To:       recipient.Email,
			Subject:  "Your subscription payment failed",
			Template: email.TemplatePaymentFailed,
			Data: email.Data{
				Organization: recipient.Organization,
				DetectedAt:   &now,
				ConsoleURL:   emails.ConsoleURL(),
			},
		}); err != nil {
			return err
		}
	}
	return nil
}
