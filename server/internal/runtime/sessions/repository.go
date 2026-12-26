package sessions

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/billing/admission"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/billing/wallet"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/telephony/recordings"
)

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
		Instructions:         row.Instructions,
		ModelConfiguration:   row.ModelConfiguration,
		AllowCallStatus:      row.AllowCallStatus,
		AllowKnowledgeSearch: row.AllowKnowledgeSearch,
		ID:                   row.ID.String(),
		OrganizationID:       row.OrganizationID.String(),
		CallID:               row.CallID.String(),
		AgentID:              row.AgentID.String(),
		Generation:           row.Generation,
		State:                row.State,
	}
	if row.RuntimeInstanceID != nil {
		s.RuntimeInstanceID = row.RuntimeInstanceID.String()
	}
	return s
}

func (r *Repository) Admit(
	ctx context.Context,
	s Session,
	policy *entitlements.Service,
	knowledgeEnabled bool,
) (Session, error) {
	org, id, instance, err := identifiers(s)
	if err != nil {
		return Session{}, err
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Session{}, err
	}
	defer tx.Rollback(ctx)
	q := r.queries.WithTx(tx)
	if err := q.SetAdmissionIsolation(ctx); err != nil {
		return Session{}, err
	}
	if _, err := policy.CheckSession(ctx, tx, org); err != nil {
		return Session{}, err
	}
	admitted, err := q.AdmitRuntimeSession(ctx, sqlc.AdmitRuntimeSessionParams{
		KnowledgeEnabled:  knowledgeEnabled,
		OrganizationID:    org,
		ID:                id,
		Generation:        s.Generation,
		RuntimeInstanceID: &instance,
	})
	if err != nil {
		return Session{}, conflict(err)
	}
	if err = recordings.Reserve(ctx, q, policy.WithTx(tx), org, id); err != nil {
		return Session{}, err
	}
	row := sqlc.RuntimeSession(admitted)
	if err = publish(ctx, tx, row, s.Generation); err != nil {
		return Session{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Session{}, err
	}
	return sessionFromRow(row), nil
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
			return r.confirmActive(ctx, s)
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

func (r *Repository) confirmActive(ctx context.Context, s Session) error {
	org, id, instance, err := identifiers(s)
	if err != nil {
		return err
	}
	assignment, err := r.queries.RuntimeAssignmentState(ctx, sqlc.RuntimeAssignmentStateParams{
		SessionID:  id,
		InstanceID: instance,
		Generation: s.Generation,
	})
	if err != nil {
		return conflict(err)
	}
	if assignment.OrganizationID != org || assignment.State != "active" {
		return ErrConflict
	}
	return nil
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
	_, err = q.FinishVoiceCall(ctx, sqlc.FinishVoiceCallParams{
		ID:        id,
		SipCallID: sipID,
	})
	if err != nil {
		return Session{}, err
	}
	row, err := q.EndedInboundSession(ctx, sqlc.EndedInboundSessionParams{
		ID:        id,
		SipCallID: sipID,
	})
	if err != nil {
		return Session{}, err
	}
	s := sessionFromRow(row)
	if err := NewRepository(tx, q).requestStop(ctx, s); err != nil {
		return Session{}, err
	}
	return s, tx.Commit(ctx)
}

// Renew locks the live assignment before metering. If escrow cannot be
// replenished, undo the provisional charge and settle once as a final stop.
func Renew(ctx context.Context, db Database, p sqlc.RenewRuntimeSessionParams) error {
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	q := sqlc.New(tx)
	row, err := q.RenewRuntimeSession(ctx, p)
	if errors.Is(err, pgx.ErrNoRows) {
		// The worker may probe before the start acknowledgement reaches Go.
		// Never advance a starting lease or treat a concurrent activation as a fence.
		_, checkErr := q.RuntimeAssignmentState(ctx, sqlc.RuntimeAssignmentStateParams(p))
		if checkErr != nil {
			return checkErr
		}
		return ErrActivating
	}
	if err != nil {
		return err
	}
	err = pgx.BeginFunc(ctx, tx, func(inner pgx.Tx) error { return admission.Renew(ctx, inner, row) })
	if err == nil {
		return tx.Commit(ctx)
	}
	if !errors.Is(err, wallet.ErrFunds) && !errors.Is(err, entitlements.ErrDenied) {
		return err
	}
	failed, e := q.FailUnfundedSession(ctx, sqlc.FailUnfundedSessionParams{
		ID:         row.ID,
		Generation: row.Generation,
	})
	if e != nil {
		return e
	}
	if e = publish(ctx, tx, failed, row.Generation); e != nil {
		return e
	}
	if e = tx.Commit(ctx); e != nil {
		return e
	}
	return err
}
