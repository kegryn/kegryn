package sessions

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/observability"
	"github.com/kegryn/kegryn/server/internal/runtime/actions"
)

// PostgreSQL evaluates lease expiry against its own clock. Fencing also
// compares updated_at so a concurrent renewal invalidates the observation.
type RecoveryJob struct {
	db      Database
	queries *sqlc.Queries
}

func NewRecoveryJob(db Database, q *sqlc.Queries) *RecoveryJob {
	return &RecoveryJob{db, q}
}

func (j *RecoveryJob) Serve(ctx context.Context, report func(error)) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			cycle, cancel := context.WithTimeout(ctx, 4*time.Second)
			err := j.Run(cycle, sqlc.ListRuntimeRecoveryCandidatesParams{BatchSize: 100})
			cancel()
			if err != nil && ctx.Err() == nil {
				report(err)
			}
		}
	}
}

func (j *RecoveryJob) Run(ctx context.Context, params sqlc.ListRuntimeRecoveryCandidatesParams) (jobErr error) {
	ctx, end := observability.StartJob(ctx, "session_recovery")
	defer func() { end(jobErr) }()

	if j.queries == nil {
		return errors.New("recovery dependencies unavailable")
	}
	rows, err := j.queries.ListRuntimeRecoveryCandidates(ctx, params)
	if err != nil {
		return err
	}
	var failures []error
	for _, row := range rows {
		_, err := transition(
			ctx,
			j.db,
			(*sqlc.Queries).FenceOrphanedRuntimeSession,
			sqlc.FenceOrphanedRuntimeSessionParams{
				ID:                row.ID,
				OrganizationID:    row.OrganizationID,
				Generation:        row.Generation,
				RuntimeInstanceID: row.RuntimeInstanceID,
				ObservedState:     row.State,
				ObservedUpdatedAt: row.UpdatedAt,
			},
			row.Generation,
		)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			failures = append(failures, err)
		}
	}
	if err := j.queries.ExpireVoiceCalls(ctx); err != nil {
		failures = append(failures, err)
	}
	tx, err := j.db.Begin(ctx)
	if err == nil {
		defer tx.Rollback(ctx)
		if err = actions.Recover(ctx, tx); err == nil {
			err = tx.Commit(ctx)
		}
	}
	return errors.Join(append(failures, err)...)
}
