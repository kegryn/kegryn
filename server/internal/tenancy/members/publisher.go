package members

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/platform/email"
)

func (r *Repository) publishMembership(ctx context.Context, tx pgx.Tx, org, user uuid.UUID, role string) error {
	if r.Emails == nil {
		return nil
	}
	subject, template := "Your organization access ended", email.TemplateMemberRemoved
	if role != "" {
		subject, template = "Your organization role changed", email.TemplateRoleChanged
	}
	recipients, err := sqlc.New(tx).ListEmailRecipients(ctx, sqlc.ListEmailRecipientsParams{
		OrganizationID: org,
		UserID:         &user,
	})
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	for _, recipient := range recipients {
		if _, err := r.Emails.QueueTx(ctx, tx, email.Request{
			To:       recipient.Email,
			Subject:  subject,
			Template: template,
			Data: email.Data{
				Organization: recipient.Organization,
				DetectedAt:   &now,
				Role:         role,
				ConsoleURL:   r.Emails.ConsoleURL(),
			},
		}); err != nil {
			return err
		}
	}
	return nil
}
