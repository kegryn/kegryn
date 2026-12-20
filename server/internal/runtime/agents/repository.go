package agents

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/pgconv"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/runtime/providers"
	"github.com/kegryn/kegryn/server/pkg/apperror"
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

// Save instructions and all three stage bindings in the same transaction.
func (r *Repository) save(
	ctx context.Context,
	org, id uuid.UUID,
	req SaveRequest,
	models *providers.ModelConfiguration,
) (sqlc.ConfiguredAgent, error) {
	var zero sqlc.ConfiguredAgent
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return zero, err
	}
	defer tx.Rollback(ctx)
	q := r.queries.WithTx(tx)

	if id == uuid.Nil {
		created, err := q.CreateAgent(ctx, sqlc.CreateAgentParams{
			OrganizationID: org,
			Name:           *req.Name,
			Instructions:   *req.Instructions,
			Status:         req.Status,
		})
		if err != nil {
			return zero, err
		}
		id = created.ID
	} else {
		_, err = q.UpdateAgent(ctx, sqlc.UpdateAgentParams{
			OrganizationID: org,
			ID:             id,
			Name:           req.Name,
			Status:         req.Status,
			Instructions:   req.Instructions,
		})
		if err != nil {
			return zero, err
		}
	}

	if req.Models != nil {
		if err := providers.BindAgent(ctx, q, org, id, *models); err != nil {
			return zero, err
		}
	}
	row, err := q.GetAgent(ctx, sqlc.GetAgentParams{
		OrganizationID: org,
		ID:             id,
	})
	if err != nil {
		return zero, err
	}
	if req.Status != nil && *req.Status == "active" && !row.Ready {
		return zero, apperror.NewConflict("agent requires three active provider bindings")
	}
	return row, tx.Commit(ctx)
}

func (r *Repository) list(
	ctx context.Context,
	org uuid.UUID,
	req ListRequest,
) ([]sqlc.ConfiguredAgent, error) {
	return r.queries.ListAgents(ctx, sqlc.ListAgentsParams{
		OrganizationID: org,
		DateFrom:       pgconv.NullableTimestamptz(req.From),
		DateTo:         pgconv.NullableTimestamptz(req.To),
		Status:         req.Status,
		SortKey:        req.SortKey,
		PageLimit:      req.Limit + 1,
		PageOffset:     req.Offset,
		Search:         req.Search,
	})
}
