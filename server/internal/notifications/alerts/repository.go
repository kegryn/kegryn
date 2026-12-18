package alerts

import (
	"context"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/platform/email"
)

// The caller holds the wallet lock through recipient selection and enqueue.
func (s *Service) queue(
	ctx context.Context,
	q *sqlc.Queries,
	org uuid.UUID,
	template string,
	data email.Data,
	period string,
) error {
	filter := sqlc.ListEmailRecipientsParams{OrganizationID: org, OwnerOnly: true}
	req := email.Request{Template: template, Data: data}
	if period != "" {
		key := org.String() + ":" + template + ":" + period
		filter.ExcludeKey = &key
		req.CancellationKey = &key
	}
	if data.GraceEndsAt != nil {
		req.Data.ExpiresAt = *data.GraceEndsAt
	}
	return s.mail.QueueRecipients(ctx, q, filter, req)
}
