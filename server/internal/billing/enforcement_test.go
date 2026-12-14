package billing_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/database/testdb"
	"github.com/kegryn/kegryn/server/internal/governance/retention"
	"github.com/kegryn/kegryn/server/internal/runtime/authorization"
	"github.com/kegryn/kegryn/server/internal/runtime/sessions"
	"github.com/kegryn/kegryn/server/internal/tenancy/members"
)

func TestUnchargedLimits(t *testing.T) {
	dsn := os.Getenv("BILLING_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	db := testdb.Open(t, dsn, "../../migrations")
	q := sqlc.New(db)
	local := entitlements.NewService(db)
	policy := entitlements.NewPolicy(local, true)
	off := entitlements.NewPolicy(local, false)
	user := func() uuid.UUID {
		id := uuid.NewString()
		u, err := q.ResolveBFFIdentityUser(ctx, sqlc.ResolveBFFIdentityUserParams{
			IdentityIssuer: "test", IdentitySubject: id, Email: id + "@example.com",
		})
		must(err)
		return u.ID
	}
	owner := user()
	organization, err := q.CreateOrganizationWithOwner(ctx, sqlc.CreateOrganizationWithOwnerParams{Name: "test", UserID: owner})
	must(err)
	org := organization.ID
	add := sqlc.AddOrganizationMemberParams{OrganizationID: org, UserID: user(), Role: "member", ActorUserID: owner}
	if _, err = members.NewRepository(db, q, policy).Add(ctx, add); !errors.Is(err, entitlements.ErrSeatLimit) {
		t.Fatalf("seat limit: %v", err)
	}
	_, err = members.NewRepository(db, q, off).Add(ctx, add)
	must(err)
	policies := retention.NewService(retention.NewRepository(q), policy)
	request := retention.UpsertRequest{Enabled: true, RetentionDays: 2}
	if _, err = policies.Upsert(ctx, org, retention.ResourceConversations, request); err == nil {
		t.Fatal("accepted two days on Developer")
	}
	request.RetentionDays = 1
	_, err = policies.Upsert(ctx, org, retention.ResourceConversations, request)
	must(err)
	if policy.CheckStorage(ctx, org) == nil {
		t.Fatal("Developer BYOS allowed")
	}
	window, err := policy.LogWindow(ctx, org)
	must(err)
	if window != 24*time.Hour {
		t.Fatal(window)
	}
	agent, err := q.CreateAgent(ctx, sqlc.CreateAgentParams{
		OrganizationID: org, Name: "test", Instructions: "Test call admission",
	})
	must(err)
	key, err := q.CreateProviderCredential(ctx, sqlc.CreateProviderCredentialParams{
		ID: uuid.New(), OrganizationID: org, Name: "test", Provider: "test", Ciphertext: "fixture",
	})
	must(err)
	for _, role := range []string{"stt", "llm", "tts"} {
		_, err = q.UpsertProviderBinding(ctx, sqlc.UpsertProviderBindingParams{
			OrganizationID: org, AgentID: agent.ID, CredentialID: key.ID, Role: role,
			Model: "test", Provider: key.Provider, VerifiedCiphertext: "fixture",
		})
		must(err)
	}
	must(q.EnableCallStatus(ctx, sqlc.EnableCallStatusParams{OrganizationID: org, AgentID: agent.ID}))
	worker := uuid.New()
	must(q.RegisterRuntimeBoot(ctx, sqlc.RegisterRuntimeBootParams{InstanceID: worker, Identity: worker.String(), Endpoint: "test"}))
	repo := sessions.NewRepository(db, q)
	type result struct {
		row sqlc.RuntimeSession
		err error
	}
	results := make(chan result, 5)
	for range cap(results) {
		call, err := q.CreateCall(ctx, sqlc.CreateCallParams{OrganizationID: org, Direction: "inbound", State: "answered", FromUri: "a", ToUri: "b"})
		must(err)
		row, err := repo.Create(ctx, org, call.ID, agent.ID)
		must(err)
		go func() {
			err := repo.Admit(ctx, sessions.Session{
				ID: row.ID.String(), OrganizationID: org.String(), Generation: row.Generation, RuntimeInstanceID: worker.String(),
			}, policy)
			results <- result{row, err}
		}()
	}
	var active []sqlc.RuntimeSession
	for range cap(results) {
		r := <-results
		if r.err == nil {
			active = append(active, r.row)
		} else if !errors.Is(r.err, entitlements.ErrCallLimit) {
			t.Fatal(r.err)
		}
	}
	if len(active) != 2 {
		t.Fatalf("admitted %d calls", len(active))
	}
	row, err := q.ActivateRuntimeSession(ctx, sqlc.ActivateRuntimeSessionParams{
		OrganizationID: org, ID: active[0].ID, Generation: active[0].Generation, RuntimeInstanceID: &worker,
	})
	must(err)
	keys, err := authorization.NewKeys()
	must(err)
	service := authorization.NewService(q, keys, policy)
	digest := sha256.Sum256([]byte("{}"))
	req := authorization.Request{
		OrganizationID: org, SessionID: row.ID, InstanceID: worker, CallID: row.CallID,
		AgentID: agent.ID, Generation: uint64(row.Generation), ToolName: "call_status",
		Operation: "read", TaskID: "task", ArgumentsDigest: digest[:],
	}
	grant, err := service.Authorize(ctx, req)
	must(err)
	_, err = keys.Verify(ctx, grant.Token)
	must(err)
	if _, err = service.Authorize(ctx, req); !errors.Is(err, authorization.ErrDenied) {
		t.Fatalf("task replay: %v", err)
	}
	req.Generation++
	req.TaskID = "other"
	if _, err = service.Authorize(ctx, req); !errors.Is(err, authorization.ErrDenied) {
		t.Fatalf("wrong generation: %v", err)
	}
	_, err = q.GetBillingCreditBalance(ctx, sqlc.GetBillingCreditBalanceParams{OrganizationID: org})
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("expected no wallet")
	}
	entries, err := q.ListBillingLedgerEntries(ctx, sqlc.ListBillingLedgerEntriesParams{OrganizationID: org, PageSize: 1})
	must(err)
	if len(entries) != 0 {
		t.Fatal("unexpected charge")
	}
}
