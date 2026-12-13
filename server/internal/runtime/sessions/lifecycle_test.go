package sessions

import (
	"context"
	"crypto/sha256"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/integrations/nats"
	"github.com/kegryn/kegryn/server/internal/platform/outbox"
	"github.com/kegryn/kegryn/server/internal/runtime/authorization"
	"github.com/kegryn/kegryn/server/internal/runtime/tools"
)

// Use the production permission, session, invocation and outbox migrations.
// Only the upstream call and agent records are reduced to the columns we use.
func lifecycleDB(t *testing.T) pgx.Tx {
	t.Helper()
	url := os.Getenv("RUNTIME_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set RUNTIME_TEST_DATABASE_URL for PostgreSQL lifecycle tests")
	}
	ctx := t.Context()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	schema := pgx.Identifier{"lifecycle_" + uuid.NewString()}.Sanitize()
	_, err = tx.Exec(ctx, "CREATE SCHEMA "+schema+"; SET LOCAL search_path TO "+schema+`;
 CREATE FUNCTION set_updated_at() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN NEW.updated_at = now(); RETURN NEW; END $$;
 CREATE TABLE agents(id uuid, organization_id uuid, status text, deleted_at timestamptz,
 PRIMARY KEY(id,organization_id));
 CREATE TABLE calls(id uuid, organization_id uuid, direction text, state text, ended_at timestamptz,
 updated_at timestamptz DEFAULT now(), PRIMARY KEY(id,organization_id));`)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"008_create_outbox", "022_create_agent_tools", "024_create_runtime_sessions", "025_create_tool_invocations"} {
		sql, err := os.ReadFile("../../../migrations/" + name + ".sql")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = tx.Exec(ctx, string(sql)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	return tx
}

func TestCallAuthorizationAndUsageLifecycle(t *testing.T) {
	ctx := t.Context()
	tx := lifecycleDB(t)
	q := sqlc.New(tx)
	digest := sha256.Sum256([]byte("{}"))
	req := authorization.Request{OrganizationID: uuid.New(), InstanceID: uuid.New(), SessionID: uuid.New(),
		AgentID: uuid.New(), Generation: 1, ToolName: "call_status", Operation: "read", TaskID: "first", ArgumentsDigest: digest[:]}
	req.CallID = req.SessionID
	_, err := tx.Exec(ctx, `
 INSERT INTO agents VALUES ($1,$2,'active',NULL);
 INSERT INTO calls(id,organization_id,state) VALUES ($3,$2,'active');
 INSERT INTO runtime_instances(id,identity,endpoint) VALUES ($4,'worker','local');
 INSERT INTO agent_tools(agent_id,organization_id,operation,name,input_schema,configuration)
 VALUES ($1,$2,'read','call_status','{}','{}');
 INSERT INTO runtime_sessions(id,organization_id,call_id,agent_id,runtime_instance_id,
 instructions,model_configuration,call_status_tool_id,state,started_at)
 SELECT $3,$2,$3,$1,$4,'test','{}',tool_id,'active',statement_timestamp()-interval '2 seconds'
 FROM agent_tools;`, pgx.QueryExecModeSimpleProtocol, req.AgentID, req.OrganizationID, req.SessionID, req.InstanceID)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("RUNTIME_ORG_MAX_SESSIONS", "1")
	repo := NewRepository(tx, q)
	next := Session{ID: uuid.NewString(), OrganizationID: req.OrganizationID.String(),
		RuntimeInstanceID: req.InstanceID.String(), Generation: 1}
	_, err = tx.Exec(ctx, `WITH incoming AS (
        INSERT INTO calls(id,organization_id,state) VALUES ($1,$2,'active')
        RETURNING id,organization_id
    )
    INSERT INTO runtime_sessions(id,organization_id,call_id,agent_id,instructions,model_configuration)
    SELECT id,organization_id,id,$3,'test','{}' FROM incoming`, uuid.MustParse(next.ID), req.OrganizationID, req.AgentID)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.Admit(ctx, next); !errors.Is(err, ErrOrgCapacity) {
		t.Fatalf("active quota: %v", err)
	}
	if err := reserveCapacity(ctx, tx, uuid.New()); err != nil {
		t.Fatalf("other tenant: %v", err)
	}
	keys, err := authorization.NewKeys()
	if err != nil {
		t.Fatal(err)
	}
	auth := authorization.NewService(q, keys)
	gateway := tools.NewGateway(q, keys)
	issue := func() tools.Execution {
		t.Helper()
		grant, err := auth.Authorize(ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		return tools.Execution{InstanceID: req.InstanceID, SessionID: req.SessionID, TaskID: req.TaskID, Token: grant.Token, Arguments: []byte("{}")}
	}
	first := issue()
	result, err := gateway.Execute(ctx, first)
	if err != nil || string(result) != `{"state":"active"}` {
		t.Fatalf("execute: %s %v", result, err)
	}
	if _, err = gateway.Execute(ctx, first); !errors.Is(err, authorization.ErrDenied) {
		t.Fatalf("replay: %v", err)
	}
	if _, err = auth.Authorize(ctx, req); !errors.Is(err, authorization.ErrDenied) {
		t.Fatalf("duplicate: %v", err)
	}
	req.TaskID = "pending"
	pending := issue()
	session := Session{ID: req.SessionID.String(), OrganizationID: req.OrganizationID.String(), RuntimeInstanceID: req.InstanceID.String(), Generation: 1}
	if err = repo.Transition(ctx, session, "active", "stopping"); err != nil {
		t.Fatal(err)
	}
	if _, err = gateway.Execute(ctx, pending); !errors.Is(err, authorization.ErrDenied) {
		t.Fatalf("pending: %v", err)
	}
	req.TaskID = "late"
	if _, err = auth.Authorize(ctx, req); !errors.Is(err, authorization.ErrDenied) {
		t.Fatalf("late: %v", err)
	}
	if err = repo.Transition(ctx, session, "stopping", "completed"); err != nil {
		t.Fatal(err)
	}
	if err = repo.Transition(ctx, session, "stopping", "completed"); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate completion: %v", err)
	}
	if err := repo.Admit(ctx, next); err != nil {
		t.Fatalf("quota release: %v", err)
	}
	verifyUsageRedelivery(t, tx, req.SessionID)
}

func verifyUsageRedelivery(t *testing.T, tx pgx.Tx, session uuid.UUID) {
	t.Helper()
	ctx := t.Context()
	var event uuid.UUID

	var expected int64
	err := tx.QueryRow(ctx, `SELECT (SELECT id FROM outbox_events WHERE subject='runtime.usage.recorded'),
 floor(extract(epoch from ended_at-started_at)*1000)::bigint FROM runtime_sessions WHERE id=$1`, session).Scan(&event, &expected)
	if err != nil || expected < 2000 {
		t.Fatalf("duration %d: %v", expected, err)
	}
	q := sqlc.New(tx)
	row, err := q.GetEventByID(ctx, sqlc.GetEventByIDParams{ID: event})
	if err != nil || row.AggregateID != session {
		t.Fatalf("usage event: %v %v", row.AggregateID, err)
	}
	publisher := outbox.NewPublisher(usageSink{q, event})
	for range 2 {
		if err = publisher.Publish(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	var total int64
	err = tx.QueryRow(ctx, `SELECT sum((metadata->>'duration_ms')::bigint)
 FROM processed_events WHERE consumer_name='usage' AND metadata->>'session_id'=$1`, session.String()).Scan(&total)
	if err != nil || total != expected {
		t.Fatalf("usage %d, want %d: %v", total, expected, err)
	}
}

// Substitute only the transport. Each delivery persists one usage receipt
// using the same consumer name and the event ID carried over the wire.
type usageSink struct {
	queries *sqlc.Queries
	event   uuid.UUID
}

func (s usageSink) PublishWithOptions(ctx context.Context, subject string, payload []byte,
	headers map[string]string, messageID string) error {
	if subject != "kegryn.event.runtime.usage.recorded" || messageID != s.event.String() ||
		headers[nats.EventIDHeader] != messageID {
		return errors.New("usage subject or identity changed on publish")
	}
	return s.queries.MarkEventProcessed(ctx, sqlc.MarkEventProcessedParams{
		ConsumerName: "usage", EventID: s.event, Metadata: payload,
	})
}
