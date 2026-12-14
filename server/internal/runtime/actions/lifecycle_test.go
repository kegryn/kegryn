package actions

import (
	"context"
	"crypto/sha256"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/integrations/nats"
	"github.com/kegryn/kegryn/server/internal/platform/outbox"
	"github.com/kegryn/kegryn/server/internal/runtime/authorization"
	"github.com/kegryn/kegryn/server/internal/runtime/sessions"
	"github.com/kegryn/kegryn/server/internal/runtime/tools"
)

func TestCallAuthorizationAndUsageLifecycle(t *testing.T) {
	ctx := t.Context()
	db := openDatabase(t)
	q := sqlc.New(db)
	digest := sha256.Sum256([]byte("{}"))
	org, agent, instance := createAgent(t, q)
	req := authorization.Request{OrganizationID: org, InstanceID: instance, AgentID: agent, Generation: 1, ToolName: "call_status", Operation: "read", TaskID: "first", ArgumentsDigest: digest[:]}
	if err := q.EnableCallStatus(ctx, sqlc.EnableCallStatusParams{OrganizationID: req.OrganizationID, AgentID: req.AgentID}); err != nil {
		t.Fatal(err)
	}
	req.SessionID = startSession(t, q, org, agent, instance)
	req.CallID = req.SessionID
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
	repo := sessions.NewRepository(db, q)
	session := sessions.Session{ID: req.SessionID.String(), OrganizationID: req.OrganizationID.String(), RuntimeInstanceID: req.InstanceID.String(), Generation: 1}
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
	if err = repo.Transition(ctx, session, "stopping", "completed"); !errors.Is(err, sessions.ErrConflict) {
		t.Fatalf("duplicate completion: %v", err)
	}
	verifyUsageRedelivery(t, q, org, req.SessionID)
}

func verifyUsageRedelivery(t *testing.T, q *sqlc.Queries, org, session uuid.UUID) {
	t.Helper()
	ctx := t.Context()
	completed, err := q.GetRuntimeSession(ctx, sqlc.GetRuntimeSessionParams{OrganizationID: org, ID: session})
	if err != nil {
		t.Fatal(err)
	}
	expected := completed.EndedAt.Time.Sub(completed.StartedAt.Time).Milliseconds()
	events, err := q.ListPendingEvents(ctx, sqlc.ListPendingEventsParams{LimitCount: 100})
	if err != nil {
		t.Fatal(err)
	}
	var row sqlc.OutboxEvent
	for _, e := range events {
		if e.AggregateID == session && e.Subject == "runtime.usage.recorded" {
			if row.ID != uuid.Nil {
				t.Fatal("duplicate usage event")
			}
			row = e
		}
	}
	if row.ID == uuid.Nil || expected <= 0 {
		t.Fatalf("missing usage event or invalid duration %d", expected)
	}
	event := row.ID
	publisher := outbox.NewPublisher(usageSink{q, event})
	for range 2 {
		if err = publisher.Publish(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	total, err := q.GetRecordedUsage(ctx, sqlc.GetRecordedUsageParams{SessionID: session.String()})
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
