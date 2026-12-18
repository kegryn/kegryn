package alerts

import (
	"context"
	"strings"

	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/platform/email"
)

func (s *Service) notify(
	ctx context.Context,
	q *sqlc.Queries,
	filter sqlc.ListAlertRecipientsParams,
	template string,
	data email.Data,
	key *string,
) error {
	recipients, err := q.ListAlertRecipients(ctx, filter)
	if err != nil {
		return err
	}
	for _, r := range recipients {
		if key != nil {
			sent, err := q.AlertAlreadyQueued(
				ctx,
				sqlc.AlertAlreadyQueuedParams{CancellationKey: key, Recipient: r.Email, Template: template},
			)
			if err != nil {
				return err
			}
			if sent {
				continue
			}
		}
		data.Organization = strings.Join(strings.Fields(r.Organization), " ")
		if data.Organization == "" {
			data.Organization = "Your organization"
		}
		if err := s.queue(ctx, q, r.Email, template, data, key); err != nil {
			return err
		}
	}
	return nil
}
