package tools

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

type Database interface {
	Begin(context.Context) (pgx.Tx, error)
}

type Repository struct {
	db      Database
	queries *sqlc.Queries
}

func NewRepository(db Database, queries *sqlc.Queries) *Repository {
	return &Repository{
		db:      db,
		queries: queries,
	}
}

func (r *Repository) permission(
	ctx context.Context,
	org, agent uuid.UUID,
) (sqlc.GetAgentToolPermissionRow, error) {
	return r.queries.GetAgentToolPermission(ctx, sqlc.GetAgentToolPermissionParams{
		OrganizationID: org,
		ID:             agent,
	})
}

// Serialize permission changes with agent archival. Never reuse a revoked
// binding ID since older sessions and invocation history still reference it.
func (r *Repository) set(ctx context.Context, org, agent uuid.UUID, enabled bool, ttl int32) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	q := r.queries.WithTx(tx)
	_, err = q.LockToolAgent(ctx, sqlc.LockToolAgentParams{
		OrganizationID: org,
		ID:             agent,
	})
	if err != nil {
		return err
	}

	if enabled {
		err = q.EnableCallStatus(ctx, sqlc.EnableCallStatusParams{
			TtlSeconds:     ttl,
			OrganizationID: org,
			AgentID:        agent,
		})
	} else {
		err = q.DisableCallStatus(ctx, sqlc.DisableCallStatusParams{
			OrganizationID: org,
			AgentID:        agent,
		})
	}
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}
