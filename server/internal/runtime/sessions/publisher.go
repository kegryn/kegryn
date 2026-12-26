package sessions

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/billing/admission"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

type Database interface {
	Begin(context.Context) (pgx.Tx, error)
}

// The session write and all its outbox records share one commit. pgx uses a
// savepoint when the caller already owns the inbound call transaction.
func transition[P any](
	ctx context.Context,
	db Database,
	write func(*sqlc.Queries, context.Context, P) (sqlc.RuntimeSession, error),
	params P,
	generation int64,
) (sqlc.RuntimeSession, error) {
	var zero sqlc.RuntimeSession
	tx, err := db.Begin(ctx)
	if err != nil {
		return zero, err
	}
	defer tx.Rollback(ctx)
	q := sqlc.New(tx)
	row, err := write(q, ctx, params)
	if err != nil {
		return zero, err
	}
	if err := publish(ctx, tx, row, generation); err != nil {
		return zero, err
	}
	return row, tx.Commit(ctx)
}

func Ensure(ctx context.Context, db Database, params sqlc.EnsureRuntimeSessionParams) error {
	write := func(q *sqlc.Queries, ctx context.Context, p sqlc.EnsureRuntimeSessionParams) (sqlc.RuntimeSession, error) {
		row, err := q.EnsureRuntimeSession(ctx, p)
		return sqlc.RuntimeSession(row), err
	}
	_, err := transition(ctx, db, write, params, 1)
	// An attach retry reads and verifies the existing assignment before starting.
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	return err
}

type sessionEvent struct {
	OrganizationID uuid.UUID `json:"organization_id"`
	SessionID      uuid.UUID `json:"session_id"`
	CallID         uuid.UUID `json:"call_id"`
	AgentID        uuid.UUID `json:"agent_id"`
	Generation     int64     `json:"generation"`
	State          string    `json:"state"`
	OccurredAt     time.Time `json:"occurred_at"`
	DurationMS     *int64    `json:"duration_ms,omitempty"`
}

func publish(ctx context.Context, tx pgx.Tx, row sqlc.RuntimeSession, generation int64) error {
	ownerGeneration := generation
	if row.State == "pending" && row.Generation > 1 {
		// Rejection announces the next generation but releases the previous hold.
		ownerGeneration--
	}
	if err := admission.Transition(ctx, tx, row, ownerGeneration); err != nil {
		return err
	}
	q := sqlc.New(tx)
	// Recovery fences the worker by advancing the stored generation. Events
	// belong to the generation that owned the session before fencing.
	event := sessionEvent{
		OrganizationID: row.OrganizationID,
		SessionID:      row.ID,
		CallID:         row.CallID,
		AgentID:        row.AgentID,
		Generation:     generation,
		State:          row.State,
		OccurredAt:     time.Now().UTC(),
	}
	enqueue := func(subject string) error {
		payload, err := json.Marshal(event)
		if err != nil {
			return err
		}
		_, err = q.InsertOutboxEvent(ctx, sqlc.InsertOutboxEventParams{
			Subject:       subject,
			AggregateType: "runtime_session",
			AggregateID:   row.ID,
			Payload:       payload,
		})
		return err
	}
	if err := enqueue("runtime.session." + row.State); err != nil || !row.EndedAt.Valid {
		return err
	}
	var duration int64
	if row.StartedAt.Valid {
		duration = row.EndedAt.Time.Sub(row.StartedAt.Time).Milliseconds()
	}
	event.DurationMS = &duration
	return enqueue("runtime.usage.recorded")
}
