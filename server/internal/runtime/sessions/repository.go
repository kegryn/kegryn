package sessions

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

type Repository struct {
	db      Database
	queries *sqlc.Queries
}

func NewRepository(db Database, queries *sqlc.Queries) *Repository {
	return &Repository{db: db, queries: queries}
}

func (r *Repository) Create(
	ctx context.Context,
	organizationID, callID, agentID uuid.UUID,
) (sqlc.RuntimeSession, error) {
	return transition(
		ctx,
		r.db,
		(*sqlc.Queries).CreateRuntimeSession,
		sqlc.CreateRuntimeSessionParams{
			OrganizationID: organizationID,
			CallID:         callID,
			AgentID:        agentID,
		},
		1,
	)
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
		Instructions:       row.Instructions,
		ModelConfiguration: row.ModelConfiguration,
		AllowCallStatus:    row.AllowCallStatus,
		ID:                 row.ID.String(),
		OrganizationID:     row.OrganizationID.String(),
		CallID:             row.CallID.String(),
		AgentID:            row.AgentID.String(),
		Generation:         row.Generation,
		State:              row.State,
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
	_, err = transition(
		ctx,
		r.db,
		(*sqlc.Queries).AdmitRuntimeSession,
		sqlc.AdmitRuntimeSessionParams{
			OrganizationID:    org,
			ID:                id,
			Generation:        s.Generation,
			RuntimeInstanceID: &instance,
		},
		s.Generation,
	)
	return conflict(err)
}

func (r *Repository) Transition(ctx context.Context, s Session, from, to string) error {
	org, id, instance, err := identifiers(s)
	if err != nil {
		return err
	}
	switch {
	case from == "starting" && to == "active":
		_, err = transition(
			ctx,
			r.db,
			(*sqlc.Queries).ActivateRuntimeSession,
			sqlc.ActivateRuntimeSessionParams{
				OrganizationID:    org,
				ID:                id,
				Generation:        s.Generation,
				RuntimeInstanceID: &instance,
			},
			s.Generation,
		)
		// A concurrent retry may have activated this exact assignment.
		if errors.Is(err, pgx.ErrNoRows) {
			current, readErr := r.Get(ctx, s.OrganizationID, s.ID)
			if readErr != nil {
				return readErr
			}
			if current.State == "active" && current.Generation == s.Generation &&
				current.RuntimeInstanceID == s.RuntimeInstanceID {
				return nil
			}
		}
	case (from == "active" || from == "starting") && to == "stopping":
		_, err = transition(
			ctx,
			r.db,
			(*sqlc.Queries).StopRuntimeSession,
			sqlc.StopRuntimeSessionParams{
				OrganizationID:    org,
				ID:                id,
				Generation:        s.Generation,
				RuntimeInstanceID: &instance,
			},
			s.Generation,
		)
	case from == "stopping" && to == "completed":
		_, err = transition(
			ctx,
			r.db,
			(*sqlc.Queries).CompleteRuntimeSession,
			sqlc.CompleteRuntimeSessionParams{
				OrganizationID:    org,
				ID:                id,
				Generation:        s.Generation,
				RuntimeInstanceID: &instance,
			},
			s.Generation,
		)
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
