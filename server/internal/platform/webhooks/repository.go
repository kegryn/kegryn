package webhooks

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

var ErrSnapshotConflict = errors.New("webhooks: source event ID was reused with a different snapshot")

type Actor struct {
	TenantID        uuid.UUID
	IdentityIssuer  string
	IdentitySubject string
}

func (a Actor) validate() error {
	if a.TenantID == uuid.Nil || a.IdentityIssuer == "" || a.IdentitySubject == "" {
		return fmt.Errorf("%w: tenant and authenticated identity are required", ErrInvalidEndpoint)
	}
	return nil
}

// Repository is the persistence boundary. Every database operation delegates
// to sqlc-generated methods; transactional ingestion uses the caller's tx.
type Repository struct {
	queries *sqlc.Queries
}

func NewRepository(queries *sqlc.Queries) *Repository {
	if queries == nil {
		return nil
	}
	return &Repository{queries: queries}
}

func (r *Repository) CreateEndpoint(
	ctx context.Context,
	actor Actor,
	input EndpointInput,
	ciphertext []byte,
	keyVersion int32,
) (sqlc.WebhookEndpoint, error) {
	if r == nil || r.queries == nil {
		return sqlc.WebhookEndpoint{}, ErrUnavailable
	}
	if err := actor.validate(); err != nil {
		return sqlc.WebhookEndpoint{}, err
	}
	if err := input.Validate(); err != nil {
		return sqlc.WebhookEndpoint{}, err
	}
	if len(ciphertext) == 0 || keyVersion < 1 {
		return sqlc.WebhookEndpoint{}, fmt.Errorf("%w: encrypted signing secret is required", ErrInvalidEndpoint)
	}
	endpoint, err := r.queries.CreateWebhookEndpoint(ctx, sqlc.CreateWebhookEndpointParams{
		TenantID:         actor.TenantID,
		Name:             input.Name,
		Url:              input.URL,
		SecretCiphertext: ciphertext,
		SecretKeyVersion: keyVersion,
		SubscribedEvents: input.SubscribedEvents,
		IdentityIssuer:   actor.IdentityIssuer,
		IdentitySubject:  actor.IdentitySubject,
	})
	if err != nil {
		return sqlc.WebhookEndpoint{}, fmt.Errorf("webhooks: create endpoint: %w", err)
	}
	return endpoint, nil
}

func (r *Repository) GetEndpoint(
	ctx context.Context,
	actor Actor,
	endpointID uuid.UUID,
) (sqlc.WebhookEndpoint, error) {
	if r == nil || r.queries == nil {
		return sqlc.WebhookEndpoint{}, ErrUnavailable
	}
	if err := actor.validate(); err != nil {
		return sqlc.WebhookEndpoint{}, err
	}
	endpoint, err := r.queries.GetWebhookEndpoint(ctx, sqlc.GetWebhookEndpointParams{
		ID:             endpointID,
		TenantID:        actor.TenantID,
		IdentityIssuer:  actor.IdentityIssuer,
		IdentitySubject: actor.IdentitySubject,
	})
	if err != nil {
		return sqlc.WebhookEndpoint{}, fmt.Errorf("webhooks: get endpoint: %w", err)
	}
	return endpoint, nil
}

func (r *Repository) ListEndpoints(
	ctx context.Context,
	actor Actor,
) ([]sqlc.WebhookEndpoint, error) {
	if r == nil || r.queries == nil {
		return nil, ErrUnavailable
	}
	if err := actor.validate(); err != nil {
		return nil, err
	}
	endpoints, err := r.queries.ListWebhookEndpoints(ctx, sqlc.ListWebhookEndpointsParams{
		TenantID:        actor.TenantID,
		IdentityIssuer:  actor.IdentityIssuer,
		IdentitySubject: actor.IdentitySubject,
	})
	if err != nil {
		return nil, fmt.Errorf("webhooks: list endpoints: %w", err)
	}
	return endpoints, nil
}

func (r *Repository) SetEndpointEnabled(
	ctx context.Context,
	actor Actor,
	endpointID uuid.UUID,
	enabled bool,
	reason *string,
) (sqlc.WebhookEndpoint, error) {
	if r == nil || r.queries == nil {
		return sqlc.WebhookEndpoint{}, ErrUnavailable
	}
	if err := actor.validate(); err != nil {
		return sqlc.WebhookEndpoint{}, err
	}
	endpoint, err := r.queries.SetWebhookEndpointEnabled(ctx, sqlc.SetWebhookEndpointEnabledParams{
		Enabled:        enabled,
		DisabledReason: reason,
		ID:             endpointID,
		TenantID:        actor.TenantID,
		IdentityIssuer:  actor.IdentityIssuer,
		IdentitySubject: actor.IdentitySubject,
	})
	if err != nil {
		return sqlc.WebhookEndpoint{}, fmt.Errorf("webhooks: change endpoint state: %w", err)
	}
	return endpoint, nil
}

func (r *Repository) DeleteEndpoint(
	ctx context.Context,
	actor Actor,
	endpointID uuid.UUID,
) error {
	if r == nil || r.queries == nil {
		return ErrUnavailable
	}
	if err := actor.validate(); err != nil {
		return err
	}
	rows, err := r.queries.DeleteWebhookEndpoint(ctx, sqlc.DeleteWebhookEndpointParams{
		ID:              endpointID,
		TenantID:         actor.TenantID,
		IdentityIssuer:   actor.IdentityIssuer,
		IdentitySubject:  actor.IdentitySubject,
	})
	if err != nil {
		return fmt.Errorf("webhooks: delete endpoint: %w", err)
	}
	if rows != 1 {
		return pgx.ErrNoRows
	}
	return nil
}

// IngestEvent stores the immutable event snapshot and its delivery fan-out in
// the same transaction. Repeated source IDs are idempotent only for an exact
// snapshot match; a changed payload or metadata is an integrity conflict.
func (r *Repository) IngestEvent(
	ctx context.Context,
	tx pgx.Tx,
	event EventSnapshot,
) (uuid.UUID, error) {
	if r == nil || r.queries == nil {
		return uuid.Nil, ErrUnavailable
	}
	if tx == nil {
		return uuid.Nil, fmt.Errorf("%w: transaction is required", ErrInvalidEvent)
	}
	if err := event.Validate(); err != nil {
		return uuid.Nil, err
	}

	queries := r.queries.WithTx(tx)
	occurredAt := pgtype.Timestamptz{Time: event.OccurredAt.UTC(), Valid: true}
	stored, err := queries.CreateWebhookEvent(ctx, sqlc.CreateWebhookEventParams{
		SourceEventID: event.SourceEventID,
		TenantID:      event.TenantID,
		EventType:     event.EventType,
		ObjectType:    event.ObjectType,
		ObjectID:      event.ObjectID,
		Payload:       []byte(event.Payload),
		OccurredAt:    occurredAt,
	})
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, fmt.Errorf("webhooks: store event snapshot: %w", err)
		}
		stored, err = queries.GetWebhookEventBySourceID(ctx, sqlc.GetWebhookEventBySourceIDParams{
			SourceEventID: event.SourceEventID,
		})
		if err != nil {
			return uuid.Nil, fmt.Errorf("webhooks: load duplicate event snapshot: %w", err)
		}
		if !sameSnapshot(stored, event) {
			return uuid.Nil, ErrSnapshotConflict
		}
	}

	if _, err := queries.CreateWebhookDeliveries(ctx, sqlc.CreateWebhookDeliveriesParams{
		EventID:   stored.ID,
		TenantID:  event.TenantID,
		EventType: event.EventType,
	}); err != nil {
		return uuid.Nil, fmt.Errorf("webhooks: fan out event deliveries: %w", err)
	}
	return stored.ID, nil
}

func sameSnapshot(stored sqlc.WebhookEvent, event EventSnapshot) bool {
	if stored.SourceEventID != event.SourceEventID || stored.TenantID != event.TenantID ||
		stored.EventType != event.EventType || stored.ObjectType != event.ObjectType ||
		stored.ObjectID != event.ObjectID || !stored.OccurredAt.Time.Equal(event.OccurredAt) {
		return false
	}
	var storedPayload, incomingPayload any
	if json.Unmarshal(stored.Payload, &storedPayload) != nil ||
		json.Unmarshal(event.Payload, &incomingPayload) != nil {
		return bytes.Equal(stored.Payload, event.Payload)
	}
	return reflect.DeepEqual(storedPayload, incomingPayload)
}
