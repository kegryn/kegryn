package sessions

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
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

func (j *RecoveryJob) Run(ctx context.Context, params sqlc.ListRuntimeRecoveryCandidatesParams) error {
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
			(*sqlc.Queries).CancelEndedCallRuntimeSession,
			sqlc.CancelEndedCallRuntimeSessionParams{
				ID:             row.ID,
				OrganizationID: row.OrganizationID,
				Generation:     row.Generation,
			},
			row.Generation,
		)
		if err == nil {
			continue
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			failures = append(failures, err)
			continue
		}
		if row.RuntimeInstanceID == nil {
			continue
		}
		_, err = transition(
			ctx,
			j.db,
			(*sqlc.Queries).FenceOrphanedRuntimeSession,
			sqlc.FenceOrphanedRuntimeSessionParams{
				ID:                row.ID,
				OrganizationID:    row.OrganizationID,
				Generation:        row.Generation,
				RuntimeInstanceID: row.RuntimeInstanceID,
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
	return errors.Join(failures...)
}
