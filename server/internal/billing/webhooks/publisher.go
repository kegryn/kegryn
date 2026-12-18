package webhooks

import (
	"context"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/platform/email"
)

func (s *Service) publishCredit(
	ctx context.Context,
	q *sqlc.Queries,
	org uuid.UUID,
	amount int64,
	source string,
) error {
	return s.Emails.QueueOwners(
		ctx,
		q,
		org,
		email.TemplateCreditsAdded,
		email.Data{AmountMicros: &amount, Source: source},
	)
}
