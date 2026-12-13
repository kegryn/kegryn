package sessions

import (
	"context"
	"errors"
	"os"
	"strconv"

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
	return sessionFromRow(row), nil
}

func sessionFromRow(row sqlc.RuntimeSession) Session {
	s := Session{
		Instructions:       row.Instructions,
		ModelConfiguration: row.ModelConfiguration,
		AllowCallStatus:    row.CallStatusToolID != nil,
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
	return s
}

var ErrOrgCapacity = errors.New("organization session limit reached")

// Serialize only competing admissions. Count in a separate statement so that
// READ COMMITTED sees the winner of any preceding lock wait.
func reserveCapacity(ctx context.Context, tx pgx.Tx, org uuid.UUID) error {
	limit := 128
	if raw, ok := os.LookupEnv("RUNTIME_ORG_MAX_SESSIONS"); ok {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			return errors.New("invalid RUNTIME_ORG_MAX_SESSIONS")
		}
		limit = n
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`,
		"runtime:capacity:"+org.String()); err != nil {
		return err
	}
	var used int64
	err := tx.QueryRow(ctx, `SELECT count(*) FROM runtime_sessions
 WHERE organization_id=$1 AND state IN ('starting','active','stopping')`, org).Scan(&used)
	if err != nil {
		return err
	}
	if used >= int64(limit) {
		return ErrOrgCapacity
	}
	return nil
}

func (r *Repository) Admit(ctx context.Context, s Session) error {
	org, id, instance, err := identifiers(s)
	if err != nil {
		return err
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = reserveCapacity(ctx, tx, org); err != nil {
		return err
	}
	_, err = transition(
		ctx,
		tx,
		(*sqlc.Queries).AdmitRuntimeSession,
		sqlc.AdmitRuntimeSessionParams{
			OrganizationID:    org,
			ID:                id,
			Generation:        s.Generation,
			RuntimeInstanceID: &instance,
		},
		s.Generation,
	)
	if err != nil {
		return conflict(err)
	}
	return tx.Commit(ctx)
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

func (r *Repository) release(ctx context.Context, s Session) error {
	org, id, instance, err := identifiers(s)
	if err != nil {
		return err
	}
	_, err = transition(
		ctx,
		r.db,
		(*sqlc.Queries).ReleaseRejectedAdmission,
		sqlc.ReleaseRejectedAdmissionParams{
			OrganizationID:    org,
			ID:                id,
			Generation:        s.Generation,
			RuntimeInstanceID: &instance,
		},
		s.Generation+1,
	)
	return conflict(err)
}

func (r *Repository) requestStop(ctx context.Context, s Session) error {
	switch s.State {
	case "pending":
		_, err := transition(ctx, r.db, (*sqlc.Queries).CancelPendingSession, sqlc.CancelPendingSessionParams{
			OrganizationID: uuid.MustParse(s.OrganizationID),
			ID:             uuid.MustParse(s.ID),
			Generation:     s.Generation,
		}, s.Generation)
		return conflict(err)
	case "starting", "active":
		return r.Transition(ctx, s, s.State, "stopping")
	default:
		return nil
	}
}

// FinishInbound commits the call, stop intent and outbox together. No worker
// RPC runs while the call and session rows are locked.
func (r *Repository) FinishInbound(ctx context.Context, id uuid.UUID, sipID string) (Session, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Session{}, err
	}
	defer tx.Rollback(ctx)
	q := r.queries.WithTx(tx)
	_, err = q.FinishVoiceCall(ctx, sqlc.FinishVoiceCallParams{ID: id, SipCallID: sipID})
	if err != nil {
		return Session{}, err
	}
	row, err := q.EndedInboundSession(ctx, sqlc.EndedInboundSessionParams{ID: id, SipCallID: sipID})
	if err != nil {
		return Session{}, err
	}
	s := sessionFromRow(row)
	if err := NewRepository(tx, q).requestStop(ctx, s); err != nil {
		return Session{}, err
	}
	return s, tx.Commit(ctx)
}
