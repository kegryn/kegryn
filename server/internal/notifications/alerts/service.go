package alerts

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/platform/email"
)

type Service struct {
	mail    *email.Service
	console string
}

func New(mail *email.Service, console string) *Service {
	return &Service{mail: mail, console: console}
}

// All callers pass queries bound to the transaction that changed the account.
func (s *Service) queue(ctx context.Context, q *sqlc.Queries, to, template string, data email.Data, key *string) error {
	now := time.Now().UTC()
	data.ConsoleURL = s.console
	data.DetectedAt = &now
	data.ExpiresAt = now.Add(24 * time.Hour)
	if data.GraceEndsAt != nil && data.GraceEndsAt.Before(data.ExpiresAt) {
		data.ExpiresAt = *data.GraceEndsAt
	}
	_, err := s.mail.QueueWithQueries(
		ctx,
		q,
		email.Request{Template: template, To: to, Data: data, CancellationKey: key},
	)
	return err
}

func (s *Service) Account(ctx context.Context, q *sqlc.Queries, to, template string, data email.Data) error {
	if s == nil {
		return nil
	}
	return s.queue(ctx, q, to, template, data, nil)
}

func (s *Service) Organization(
	ctx context.Context,
	q *sqlc.Queries,
	org uuid.UUID,
	user *uuid.UUID,
	template string,
	data email.Data,
) error {
	if s == nil {
		return nil
	}
	return s.notify(ctx, q, sqlc.ListAlertRecipientsParams{OrganizationID: org, UserID: user}, template, data, nil)
}

// Recurring checks hold the wallet lock through both the lookup and the enqueue.
func (s *Service) Billing(
	ctx context.Context,
	q *sqlc.Queries,
	org uuid.UUID,
	template string,
	data email.Data,
	period string,
) error {
	if s == nil {
		return nil
	}
	var key *string
	if period != "" {
		value := org.String() + ":" + template + ":" + period
		key = &value
	}
	return s.notify(ctx, q, sqlc.ListAlertRecipientsParams{OrganizationID: org, OwnerOnly: true}, template, data, key)
}

func (s *Service) Security(ctx context.Context, q *sqlc.Queries, org uuid.UUID, event string) error {
	if s == nil {
		return nil
	}
	return s.notify(
		ctx,
		q,
		sqlc.ListAlertRecipientsParams{OrganizationID: org, OwnerOnly: true},
		email.TemplateSecurityAlert,
		email.Data{Event: event, SecurityURL: s.console},
		nil,
	)
}

// Use the endpoint ID because webhook URLs may contain secrets.
func (s *Service) WebhookDisabled(ctx context.Context, q *sqlc.Queries, org, endpoint uuid.UUID, at time.Time) error {
	data := email.Data{
		EndpointName: endpoint.String(),
		Reason:       "Repeated delivery failures",
		DisabledAt:   &at,
		WebhookURL:   s.console,
	}
	return s.notify(
		ctx,
		q,
		sqlc.ListAlertRecipientsParams{OrganizationID: org, OwnerOnly: true},
		email.TemplateWebhookDisabled,
		data,
		nil,
	)
}
