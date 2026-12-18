package webhooks

import (
	"context"

	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/platform/email"
)

func (r *Repository) publishDisablement(
	c context.Context,
	q *sqlc.Queries,
	row sqlc.MarkWebhookDeliveryFailedRow,
	autoDisableAfter int32,
) error {
	if row.ConsecutiveFailures != autoDisableAfter || row.DisabledReason == nil ||
		*row.DisabledReason != "failure_threshold" {
		return nil
	}
	// Endpoint URLs can contain secrets. Only send the opaque ID.
	return r.emails.QueueOwners(
		c,
		q,
		row.OrganizationID,
		email.TemplateWebhookDisabled,
		email.Data{
			EndpointName: row.EndpointID.String(),
			DisabledAt:   &row.DisabledAt.Time,
			Reason:       "Repeated delivery failures",
			WebhookURL:   r.emails.ConsoleURL(),
		},
	)
}
