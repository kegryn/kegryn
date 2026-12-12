package sessions

import (
	"context"
	"errors"

	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

// RecoveryInspector must distinguish confirmed lease loss from an
// unavailable lease store. Unknown ownership must not trigger reassignment.
type RecoveryInspector interface {
	ConfirmedOrphan(context.Context, sqlc.RuntimeSession) (bool, error)
}

type RecoveryJob struct {
	queries   *sqlc.Queries
	inspector RecoveryInspector
}

func NewRecoveryJob(queries *sqlc.Queries, inspector RecoveryInspector) *RecoveryJob {
	return &RecoveryJob{queries: queries, inspector: inspector}
}

func (j *RecoveryJob) Run(ctx context.Context, params sqlc.ListRuntimeRecoveryCandidatesParams) error {
	if j.queries == nil || j.inspector == nil {
		return errors.New("recovery dependencies unavailable")
	}
	rows, err := j.queries.ListRuntimeRecoveryCandidates(ctx, params)
	if err != nil {
		return err
	}
	var failures []error
	for _, row := range rows {
		orphan, err := j.inspector.ConfirmedOrphan(ctx, row)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if !orphan || row.RuntimeInstanceID == nil {
			continue
		}
		_, err = j.queries.FenceOrphanedRuntimeSession(ctx, sqlc.FenceOrphanedRuntimeSessionParams{
			ID: row.ID, OrganizationID: row.OrganizationID,
			Generation: row.Generation, RuntimeInstanceID: row.RuntimeInstanceID,
			ObservedUpdatedAt: row.UpdatedAt,
		})
		if err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}
