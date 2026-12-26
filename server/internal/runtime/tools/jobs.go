package tools

import (
	"context"
	"errors"
	"time"

	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

// RecoveryJob closes stale ledger entries without replaying an executor.
type RecoveryJob struct {
	queries *sqlc.Queries
}

func NewRecoveryJob(queries *sqlc.Queries) *RecoveryJob {
	return &RecoveryJob{queries: queries}
}

func (j *RecoveryJob) Run(ctx context.Context, report func(error)) error {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		batchCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		expired, expiryErr := j.queries.ExpireUnusedToolGrants(batchCtx)
		interrupted, readErr := j.queries.FailInterruptedReadTools(batchCtx)
		cancel()
		err := errors.Join(expiryErr, readErr)
		if err != nil && ctx.Err() == nil {
			report(err)
		}
		if err == nil && (expired == 100 || interrupted == 100) {
			continue
		}
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
	return ctx.Err()
}
