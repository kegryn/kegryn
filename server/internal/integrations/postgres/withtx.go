package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

const rollbackTimeout = 5 * time.Second

// WithTx executes fn within a PostgreSQL transaction.
// The transaction is committed when fn succeeds and rolled back otherwise.
func (c *Client) WithTx(ctx context.Context, fn func(pgx.Tx) error) error {
	if c == nil || c.pool == nil {
		return ErrClientClosed
	}
	if ctx == nil {
		return fmt.Errorf("%w: context is required", ErrInvalidConfig)
	}
	if fn == nil {
		return errors.New("postgres: transaction callback is required")
	}

	tx, err := c.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("postgres: begin transaction: %w", err)
	}

	defer func() {
		rollbackCtx, cancel := context.WithTimeout(context.Background(), rollbackTimeout)
		defer cancel()
		_ = tx.Rollback(rollbackCtx)
	}()

	if err := fn(tx); err != nil {
		return fmt.Errorf("postgres: execute transaction: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("postgres: commit transaction: %w", err)
	}

	return nil
}
