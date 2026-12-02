package outbox

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

var ErrLeaseLost = errors.New("outbox: event lease is no longer owned by this worker")

// Repository persists events through sqlc-generated queries only.
type Repository struct {
	queries *sqlc.Queries
}

func NewRepository(queries *sqlc.Queries) *Repository {
	if queries == nil {
		return nil
	}
	return &Repository{queries: queries}
}

// Create appends an event using the caller's transaction. The caller owns
// commit and rollback so the event remains atomic with its domain mutation.
func (r *Repository) Create(ctx context.Context, tx pgx.Tx, event Event) (uuid.UUID, error) {
	if r == nil || r.queries == nil {
		return uuid.Nil, ErrUnavailable
	}
	if tx == nil {
		return uuid.Nil, fmt.Errorf("%w: transaction is required", ErrInvalidEvent)
	}
	if err := event.Validate(); err != nil {
		return uuid.Nil, err
	}

	headers := event.Headers
	if len(headers) == 0 {
		headers = []byte("{}")
	}
	created, err := r.queries.WithTx(tx).CreateOutboxEvent(ctx, sqlc.CreateOutboxEventParams{
		Subject:       event.Subject,
		AggregateType: event.AggregateType,
		AggregateID:   event.AggregateID,
		Payload:       []byte(event.Payload),
		Headers:       headers,
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("outbox: create event: %w", err)
	}
	return created.ID, nil
}

// MarkProcessed records a consumer's successful handling. inserted is false
// when the same consumer has already processed the event.
func (r *Repository) MarkProcessed(ctx context.Context, consumer string, eventID uuid.UUID) (bool, error) {
	if r == nil || r.queries == nil {
		return false, ErrUnavailable
	}
	if consumer == "" || eventID == uuid.Nil {
		return false, fmt.Errorf("%w: consumer and event ID are required", ErrInvalidEvent)
	}
	rows, err := r.queries.MarkEventProcessed(ctx, sqlc.MarkEventProcessedParams{
		ConsumerName: consumer,
		EventID:      eventID,
	})
	if err != nil {
		return false, fmt.Errorf("outbox: mark event processed: %w", err)
	}
	return rows == 1, nil
}
