package agents

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/runtime/providers"
)

type Database interface {
	Begin(context.Context) (pgx.Tx, error)
}

type Repository struct {
	db      Database
	queries *sqlc.Queries
}

func NewRepository(db Database, queries *sqlc.Queries) *Repository {
	return &Repository{db: db, queries: queries}
}

func (r *Repository) GetVersion(ctx context.Context, org, id uuid.UUID) (sqlc.ConfiguredAgentVersion, error) {
	return r.queries.GetAgentVersion(ctx, sqlc.GetAgentVersionParams{
		OrganizationID: org,
		ID:             id,
	})
}

// Take a per-agent lock before the MAX(version) query takes its snapshot.
func (r *Repository) publish(
	ctx context.Context,
	params sqlc.CreateAgentVersionParams,
	models providers.ModelConfiguration,
) (sqlc.ConfiguredAgentVersion, error) {
	var version sqlc.ConfiguredAgentVersion
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return version, err
	}
	defer tx.Rollback(ctx)
	q := r.queries.WithTx(tx)
	_, err = q.LockAgentForPublish(
		ctx,
		sqlc.LockAgentForPublishParams{
			OrganizationID: params.OrganizationID,
			ID:             params.AgentID,
		},
	)
	if err != nil {
		return version, err
	}
	created, err := q.CreateAgentVersion(ctx, params)
	if err != nil {
		return version, err
	}
	if err := providers.BindVersion(ctx, q, params.OrganizationID, created.ID, models); err != nil {
		return version, err
	}
	version, err = q.GetAgentVersion(
		ctx,
		sqlc.GetAgentVersionParams{
			OrganizationID: params.OrganizationID,
			ID:             created.ID,
		},
	)
	if err != nil {
		return version, err
	}
	return version, tx.Commit(ctx)
}
