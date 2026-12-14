package entitlements

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

type Service struct{ queries *sqlc.Queries }

func NewService(db sqlc.DBTX) *Service { return &Service{queries: sqlc.New(db)} }

func (s *Service) WithTx(tx pgx.Tx) *Service { return &Service{queries: s.queries.WithTx(tx)} }

func (s *Service) Resolve(ctx context.Context, org uuid.UUID, now time.Time) (plans.Plan, error) {
	state, err := load(ctx, s.queries, org)
	if err != nil {
		return plans.Plan{}, err
	}
	if !state.Enabled || state.Code == plans.Enterprise {
		return plans.Plan{}, ErrDenied
	}
	if !state.paid(now) {
		return plans.Lookup(plans.Developer)
	}
	return plans.Lookup(state.Code)
}
