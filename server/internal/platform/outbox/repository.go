package outbox

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type transaction interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

// Repository writes outbox records using the transaction supplied by the caller.
// This keeps the business mutation and its event in the same database transaction.
type Repository struct{}

func NewRepository() *Repository {
	return &Repository{}
}

func (r *Repository) Create(ctx context.Context, tx pgx.Tx, event Event) (uuid.UUID, error) {
	if r == nil {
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

	var id uuid.UUID
	err := tx.QueryRow(ctx, `
		INSERT INTO outbox_events (
			subject,
			aggregate_type,
			aggregate_id,
			payload,
			headers
		)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id
	`,
		event.Subject,
		event.AggregateType,
		event.AggregateID,
		[]byte(event.Payload),
		[]byte(headers),
	).Scan(&id)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return uuid.Nil, err
		}
		return uuid.Nil, fmt.Errorf("outbox: create event: %w", err)
	}
	return id, nil
}
