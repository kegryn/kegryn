package outbox

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Service records domain events in the caller's transaction.
type Service struct {
	repository *Repository
}

func NewService(repository *Repository) *Service {
	if repository == nil {
		return nil
	}
	return &Service{repository: repository}
}

// Record appends an event without committing or rolling back tx.
func (s *Service) Record(ctx context.Context, tx pgx.Tx, event Event) (uuid.UUID, error) {
	if s == nil || s.repository == nil {
		return uuid.Nil, ErrUnavailable
	}
	return s.repository.Create(ctx, tx, event)
}

// MarkProcessed records successful consumer handling and reports whether this
// call inserted the idempotency key or encountered an existing key.
func (s *Service) MarkProcessed(ctx context.Context, consumer string, eventID uuid.UUID) (bool, error) {
	if s == nil || s.repository == nil {
		return false, ErrUnavailable
	}
	return s.repository.MarkProcessed(ctx, consumer, eventID)
}
