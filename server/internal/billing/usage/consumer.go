package usage

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Consume acknowledges a meter event only after both the record and ledger commit.
func (s *Service) Consume(ctx context.Context, r Record) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error { return s.Settle(ctx, tx, r) })
}
