package credentials

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/platform/email"
)

func (r *Repository) publishTokenEvent(ctx context.Context, tx pgx.Tx, org uuid.UUID, event string) error {
	if r.Emails == nil {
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
		if _, err := r.Emails.QueueTx(ctx, tx, email.Request{
			To:       recipient.Email,
			Subject:  "Review your Kegryn security activity",
			Template: email.TemplateSecurityAlert,
			Data: email.Data{
				Organization: recipient.Organization,
				DetectedAt:   &now,
				Event:        event,
				SecurityURL:  r.Emails.ConsoleURL(),
			},
		}); err != nil {
			return err
		}
	}
	return nil
}
