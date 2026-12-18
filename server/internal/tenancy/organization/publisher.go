package organization

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/platform/email"
)

func (r *Repository) publishDeletion(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	if r.Emails == nil {
		return nil
	}
	recipients, err := sqlc.New(tx).ListEmailRecipients(ctx, sqlc.ListEmailRecipientsParams{
		OrganizationID: id,
	})
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	for _, recipient := range recipients {
		if _, err := r.Emails.QueueTx(ctx, tx, email.Request{
			To:       recipient.Email,
			Subject:  "Your organization was deleted",
			Template: email.TemplateOrganizationDeleted,
			Data: email.Data{
				Organization: recipient.Organization,
				DetectedAt:   &now,
			},
		}); err != nil {
			return err
		}
	}
	return nil
}
