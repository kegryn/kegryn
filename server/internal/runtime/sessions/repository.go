package sessions

import (
	"context"
	"database/sql"
	"errors"
)

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// Admit reserves a persisted session only for a currently answered or active call.
func (r *Repository) Admit(ctx context.Context, s Session) error {
	result, err := r.db.ExecContext(ctx, `
		UPDATE runtime_sessions AS s
		SET state = 'starting', runtime_instance_id = $4
		WHERE s.id = $1 AND s.organization_id = $2 AND s.generation = $3
		  AND s.state = 'pending'
		  AND EXISTS (SELECT 1 FROM calls c WHERE c.id = s.call_id
		    AND c.organization_id = s.organization_id AND c.state IN ('answered', 'active'))
		  AND EXISTS (SELECT 1 FROM runtime_instances i WHERE i.id = $4 AND i.status = 'registered')
	`, s.ID, s.OrganizationID, s.Generation, s.RuntimeInstanceID)
	return affected(result, err)
}

func (r *Repository) Transition(ctx context.Context, s Session, from, to string) error {
	result, err := r.db.ExecContext(ctx, `
		UPDATE runtime_sessions
		SET state = $6,
		    started_at = CASE WHEN $6 = 'active' THEN COALESCE(started_at, now()) ELSE started_at END,
		    ended_at = CASE WHEN $6 = 'completed' THEN now() ELSE ended_at END
		WHERE id = $1 AND organization_id = $2 AND generation = $3
		  AND runtime_instance_id = $4 AND state = $5
	`, s.ID, s.OrganizationID, s.Generation, s.RuntimeInstanceID, from, to)
	return affected(result, err)
}

func (r *Repository) Get(ctx context.Context, organizationID, id string) (Session, error) {
	var s Session
	err := r.db.QueryRowContext(ctx, `
		SELECT id, organization_id, call_id, agent_version_id,
		       COALESCE(runtime_instance_id::text, ''), generation
		FROM runtime_sessions WHERE organization_id = $1 AND id = $2
	`, organizationID, id).Scan(&s.ID, &s.OrganizationID, &s.CallID, &s.AgentVersionID, &s.RuntimeInstanceID, &s.Generation)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, ErrConflict
	}
	return s, err
}

func affected(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrConflict
	}
	return nil
}
