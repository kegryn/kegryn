package sessions

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

type Repository struct {
	queries *sqlc.Queries
}

func NewRepository(queries *sqlc.Queries) *Repository {
	return &Repository{queries: queries}
}

func (r *Repository) Create(
	ctx context.Context,
	organizationID, callID, agentVersionID uuid.UUID,
) (sqlc.RuntimeSession, error) {
	return r.queries.CreateRuntimeSession(ctx, sqlc.CreateRuntimeSessionParams{
		OrganizationID: organizationID,
		CallID:         callID,
		AgentVersionID: agentVersionID,
	})
}

func (r *Repository) Get(ctx context.Context, organizationID, id string) (Session, error) {
	org, err := uuid.Parse(organizationID)
	if err != nil {
		return Session{}, err
	}
	sessionID, err := uuid.Parse(id)
	if err != nil {
		return Session{}, err
	}
	row, err := r.queries.GetRuntimeSession(ctx, sqlc.GetRuntimeSessionParams{
		OrganizationID: org,
		ID:             sessionID,
	})
	if err != nil {
		return Session{}, conflict(err)
	}
	s := Session{
		ID:             row.ID.String(),
		OrganizationID: row.OrganizationID.String(),
		CallID:         row.CallID.String(),
		AgentVersionID: row.AgentVersionID.String(),
		Generation:     row.Generation,
		State:          row.State,
	}
	if row.RuntimeInstanceID != nil {
		s.RuntimeInstanceID = row.RuntimeInstanceID.String()
	}
	return s, nil
}

func (r *Repository) Admit(ctx context.Context, s Session) error {
	org, id, instance, err := identifiers(s)
	if err != nil {
		return err
	}
	_, err = r.queries.AdmitRuntimeSession(ctx, sqlc.AdmitRuntimeSessionParams{
		OrganizationID:    org,
		ID:                id,
		Generation:        s.Generation,
		RuntimeInstanceID: &instance,
	})
	return conflict(err)
}

func (r *Repository) Transition(ctx context.Context, s Session, from, to string) error {
	org, id, instance, err := identifiers(s)
	if err != nil {
		return err
	}
	switch {
	case from == "starting" && to == "active":
		_, err = r.queries.ActivateRuntimeSession(ctx, sqlc.ActivateRuntimeSessionParams{
			OrganizationID:    org,
			ID:                id,
			Generation:        s.Generation,
			RuntimeInstanceID: &instance,
		})
	case (from == "active" || from == "starting") && to == "stopping":
		_, err = r.queries.StopRuntimeSession(ctx, sqlc.StopRuntimeSessionParams{
			OrganizationID:    org,
			ID:                id,
			Generation:        s.Generation,
			RuntimeInstanceID: &instance,
		})
	case from == "stopping" && to == "completed":
		_, err = r.queries.CompleteRuntimeSession(ctx, sqlc.CompleteRuntimeSessionParams{
			OrganizationID:    org,
			ID:                id,
			Generation:        s.Generation,
			RuntimeInstanceID: &instance,
		})
	default:
		return ErrConflict
	}
	return conflict(err)
}

func identifiers(s Session) (org, id, instance uuid.UUID, err error) {
	if org, err = uuid.Parse(s.OrganizationID); err != nil {
		return
	}
	if id, err = uuid.Parse(s.ID); err != nil {
		return
	}
	instance, err = uuid.Parse(s.RuntimeInstanceID)
	return
}

func conflict(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrConflict
	}
	return err
}
