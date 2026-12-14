package usage

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Consume acknowledges a meter event only after both the record and ledger commit.
func Consume(ctx context.Context, db *pgxpool.Pool, r Record) error {
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error { return settle(ctx, tx, r) })
}
