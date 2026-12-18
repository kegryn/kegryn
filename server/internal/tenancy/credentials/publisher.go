package credentials

import (
	"context"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/platform/email"
)

func (r *Repository) publishTokenEvent(ctx context.Context, q *sqlc.Queries, org uuid.UUID, event string) error {
	if r.Emails == nil {
		return nil
	}
	return r.Emails.QueueOwners(
		ctx,
		q,
		org,
		email.TemplateSecurityAlert,
		email.Data{Event: event, SecurityURL: r.Emails.ConsoleURL()},
	)
}
