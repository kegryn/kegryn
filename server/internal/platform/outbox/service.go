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

	return &Service{
		repository: repository,
	}
}

// Record appends an event without committing or rolling back tx.
// The caller owns the transaction lifecycle.
func (s *Service) Record(ctx context.Context, tx pgx.Tx, event Event) (uuid.UUID, error) {
	if s == nil || s.repository == nil {
		return uuid.Nil, ErrUnavailable
	}

	return s.repository.Create(ctx, tx, event)
}
