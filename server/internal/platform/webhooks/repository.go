package webhooks

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/pgconv"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

type Repository struct {
	queries *sqlc.Queries
}

func NewRepository(queries *sqlc.Queries) *Repository {
	return &Repository{queries: queries}
}

func (r *Repository) WithTx(tx pgx.Tx) *Repository {
	return NewRepository(r.queries.WithTx(tx))
}

func (r *Repository) Create(
	ctx context.Context,
	org uuid.UUID,
	req CreateRequest,
	secret []byte,
) (sqlc.WebhookEndpoint, error) {
	return r.queries.CreateWebhookEndpoint(
		ctx,
		sqlc.CreateWebhookEndpointParams{
			OrganizationID:   org,
			Url:              req.URL,
			SigningSecret:    secret,
			SubscribedEvents: req.SubscribedEvents,
			Enabled:          req.Enabled,
		},
	)
}

func (r *Repository) List(
	ctx context.Context,
	org uuid.UUID,
	req ListRequest,
) ([]sqlc.WebhookEndpoint, error) {
	return r.queries.ListWebhookEndpointsByOrganizationID(
		ctx,
		sqlc.ListWebhookEndpointsByOrganizationIDParams{
			OrganizationID: org,
			DateFrom:       pgconv.NullableTimestamptz(req.From),
			DateTo:         pgconv.NullableTimestamptz(req.To),
			Enabled:        req.Enabled,
			SortKey:        req.SortKey,
			PageLimit:      req.Limit + 1,
			PageOffset:     req.Offset,
			Search:         req.Search,
		},
	)
}

func (r *Repository) Get(ctx context.Context, org, id uuid.UUID) (sqlc.WebhookEndpoint, error) {
	return r.queries.GetWebhookEndpointByID(ctx, sqlc.GetWebhookEndpointByIDParams{
		ID:             id,
		OrganizationID: org,
	})
}

func (r *Repository) Update(
	ctx context.Context,
	org, id uuid.UUID,
	req UpdateRequest,
) (sqlc.WebhookEndpoint, error) {
	return r.queries.UpdateWebhookEndpoint(
		ctx,
		sqlc.UpdateWebhookEndpointParams{
			ID:               id,
			OrganizationID:   org,
			Url:              req.URL,
			SubscribedEvents: optionalSubscribedEvents(req.SubscribedEvents),
			Enabled:          req.Enabled,
		},
	)
}

func (r *Repository) Disable(ctx context.Context, org, id uuid.UUID) error {
	return r.queries.DisableWebhookEndpoint(ctx, sqlc.DisableWebhookEndpointParams{
		ID:             id,
		OrganizationID: org,
	})
}

func (r *Repository) RotateSecret(
	ctx context.Context,
	org, id uuid.UUID,
	secret []byte,
) (sqlc.WebhookEndpoint, error) {
	return r.queries.RotateWebhookEndpointSecret(
		ctx,
		sqlc.RotateWebhookEndpointSecretParams{
			ID:             id,
			OrganizationID: org,
			SigningSecret:  secret,
		},
	)
}

func (r *Repository) ListDeliveries(
	ctx context.Context,
	org, id uuid.UUID,
	req DeliveryListRequest,
) ([]sqlc.WebhookDelivery, error) {
	return r.queries.ListWebhookDeliveriesForEndpoint(
		ctx,
		sqlc.ListWebhookDeliveriesForEndpointParams{
			OrganizationID: org,
			EndpointID:     id,
			DateFrom:       pgconv.NullableTimestamptz(req.From),
			DateTo:         pgconv.NullableTimestamptz(req.To),
			Status:         req.Status,
			SortKey:        req.SortKey,
			PageLimit:      req.Limit + 1,
			PageOffset:     req.Offset,
		},
	)
}

func (r *Repository) GetDelivery(ctx context.Context, org, id uuid.UUID) (sqlc.WebhookDelivery, error) {
	return r.queries.GetWebhookDelivery(ctx, sqlc.GetWebhookDeliveryParams{
		ID:             id,
		OrganizationID: org,
	})
}

func (r *Repository) Retry(ctx context.Context, org, id uuid.UUID) (sqlc.WebhookDelivery, error) {
	return r.queries.RetryWebhookDelivery(ctx, sqlc.RetryWebhookDeliveryParams{
		ID:             id,
		OrganizationID: org,
	})
}

func (r *Repository) Cancel(ctx context.Context, org, id uuid.UUID) error {
	_, err := r.queries.CancelWebhookDeliveriesForEndpoint(
		ctx,
		sqlc.CancelWebhookDeliveriesForEndpointParams{
			EndpointID:     id,
			OrganizationID: org,
		},
	)
	return err
}

func (r *Repository) CreateEvent(ctx context.Context, event InboundEvent) (sqlc.WebhookEvent, error) {
	return r.queries.CreateWebhookEvent(ctx, sqlc.CreateWebhookEventParams{
		ID:             event.ID,
		OrganizationID: event.OrganizationID,
		EventType:      event.EventType,
		ObjectType:     event.ObjectType,
		ObjectID:       event.ObjectID,
		Payload:        event.Payload,
		OccurredAt:     pgconv.TimeToTimestamptz(event.OccurredAt),
	})
}

func (r *Repository) GetEvent(ctx context.Context, org, id uuid.UUID) (sqlc.WebhookEvent, error) {
	return r.queries.GetWebhookEvent(ctx, sqlc.GetWebhookEventParams{
		ID:             id,
		OrganizationID: org,
	})
}

func (r *Repository) CreateDeliveriesForEvent(
	ctx context.Context,
	id uuid.UUID,
	at time.Time,
) (int64, error) {
	return r.queries.CreateWebhookDeliveriesForEvent(ctx, sqlc.CreateWebhookDeliveriesForEventParams{
		EventID:       id,
		NextAttemptAt: pgconv.TimeToTimestamptz(at),
	})
}

func (r *Repository) ClaimDeliveries(
	ctx context.Context,
	workerID string,
	staleBefore time.Time,
	limit int32,
) ([]sqlc.ClaimWebhookDeliveriesRow, error) {
	return r.queries.ClaimWebhookDeliveries(ctx, sqlc.ClaimWebhookDeliveriesParams{
		WorkerID:    &workerID,
		StaleBefore: pgconv.TimeToTimestamptz(staleBefore),
		LimitCount:  limit,
	})
}

func (r *Repository) MarkDeliverySucceeded(
	ctx context.Context,
	workerID string,
	id uuid.UUID,
	attempt DeliveryAttempt,
) error {
	_, err := r.queries.MarkWebhookDeliverySucceeded(ctx, sqlc.MarkWebhookDeliverySucceededParams{
		ResponseStatus: attempt.StatusCode,
		ResponseBody:   attempt.Body,
		ID:             id,
		WorkerID:       &workerID,
	})
	return err
}

func (r *Repository) ScheduleDeliveryRetry(
	ctx context.Context,
	workerID string,
	id uuid.UUID,
	at time.Time,
	attempt DeliveryAttempt,
) error {
	message := attemptError(attempt)
	_, err := r.queries.ScheduleWebhookDeliveryRetry(ctx, sqlc.ScheduleWebhookDeliveryRetryParams{
		NextAttemptAt:  pgconv.TimeToTimestamptz(at),
		ResponseStatus: attempt.StatusCode,
		ResponseBody:   attempt.Body,
		LastError:      &message,
		ID:             id,
		WorkerID:       &workerID,
	})
	return err
}

func (r *Repository) markDeliveryFailed(
	ctx context.Context,
	workerID string,
	id uuid.UUID,
	attempt DeliveryAttempt,
	autoDisableAfter int32,
) (sqlc.MarkWebhookDeliveryFailedRow, error) {
	message := attemptError(attempt)
	params := sqlc.MarkWebhookDeliveryFailedParams{
		ResponseStatus:   attempt.StatusCode,
		ResponseBody:     attempt.Body,
		LastError:        &message,
		ID:               id,
		WorkerID:         &workerID,
		AutoDisableAfter: autoDisableAfter,
	}
	return r.queries.MarkWebhookDeliveryFailed(ctx, params)
}

func optionalSubscribedEvents(events *[]string) []string {
	if events == nil {
		return nil
	}
	return *events
}

func attemptError(attempt DeliveryAttempt) string {
	if attempt.Err != nil {
		return attempt.Err.Error()
	}
	if attempt.StatusCode != nil {
		return fmt.Sprintf("webhook endpoint returned HTTP %d", *attempt.StatusCode)
	}
	return "webhook delivery failed"
}
