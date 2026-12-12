package placement

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

// LeaseStore must atomically enforce instance presence, capacity and
// generation-specific ownership. An unavailable store must fail closed.
type LeaseStore interface {
	Acquire(context.Context, Lease, time.Duration) (bool, error)
	Refresh(context.Context, Lease, time.Duration) error
	Release(context.Context, Lease) error
}

type Service struct {
	queries *sqlc.Queries
	leases  LeaseStore
	ttl     time.Duration
}

func NewService(queries *sqlc.Queries, leases LeaseStore, ttl time.Duration) (*Service, error) {
	if queries == nil || leases == nil || ttl <= 0 {
		return nil, errors.New("invalid placement dependencies")
	}
	return &Service{queries: queries, leases: leases, ttl: ttl}, nil
}

func (s *Service) Place(ctx context.Context, sessionID uuid.UUID, generation int64) (Lease, error) {
	if sessionID == uuid.Nil || generation <= 0 {
		return Lease{}, errors.New("invalid session fence")
	}
	candidates, err := s.queries.ListPlacementCandidates(ctx)
	if err != nil {
		return Lease{}, err
	}
	for _, candidate := range candidates {
		lease := Lease{InstanceID: candidate.ID, SessionID: sessionID, Generation: generation}
		acquired, err := s.leases.Acquire(ctx, lease, s.ttl)
		if err != nil {
			return Lease{}, err
		}
		if acquired {
			return lease, nil
		}
	}
	return Lease{}, ErrNoCapacity
}

func (s *Service) Refresh(ctx context.Context, lease Lease) error {
	return s.leases.Refresh(ctx, lease, s.ttl)
}

func (s *Service) Release(ctx context.Context, lease Lease) error {
	return s.leases.Release(ctx, lease)
}
