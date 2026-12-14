package actions

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

type Database interface {
	sqlc.DBTX
	Begin(context.Context) (pgx.Tx, error)
}

type Repository struct {
	db Database
	*sqlc.Queries
}

func NewRepository(db Database) *Repository { return &Repository{db: db, Queries: sqlc.New(db)} }

func (r *Repository) setPermission(ctx context.Context, org, agent, actor uuid.UUID, name, mode string, c connector) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	q := r.Queries.WithTx(tx)
	_, err = q.LockToolAgent(ctx, sqlc.LockToolAgentParams{OrganizationID: org, ID: agent})
	if err != nil {
		return err
	}
	err = q.DisableChangedAction(ctx, sqlc.DisableChangedActionParams{
		OrganizationID: org, AgentID: agent, Name: name, Mode: mode, Binding: c.binding(),
	})
	if err != nil {
		return err
	}
	if mode != "disabled" {
		affected, err := q.PinActionRegion(ctx, sqlc.PinActionRegionParams{OrganizationID: org, Region: c.Region})
		if err != nil {
			return err
		}
		if affected != 1 {
			return denied
		}
		err = q.EnableAction(ctx, sqlc.EnableActionParams{
			OrganizationID: org, AgentID: agent, Name: name, Description: c.Description,
			Mode: mode, Binding: c.binding(), Region: c.Region,
		})
		if err != nil {
			return err
		}
	}
	err = q.RecordActionPermission(ctx, sqlc.RecordActionPermissionParams{
		OrganizationID: org, AgentID: agent, Name: name, Decision: mode, ActorID: actor,
	})
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *Repository) events(ctx context.Context, org, call uuid.UUID, after int64, receipts bool) ([]sqlc.ActionEvent, error) {
	if receipts {
		return r.ListActionReceipts(ctx, sqlc.ListActionReceiptsParams{OrganizationID: org, CallID: call, AfterSequence: after})
	}
	params := sqlc.ListActionEventsParams{OrganizationID: org, AfterSequence: after}
	if call != uuid.Nil {
		params.CallID = &call
	}
	return r.ListActionEvents(ctx, params)
}
