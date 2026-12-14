package billing_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/billing/usage"
	"github.com/kegryn/kegryn/server/internal/billing/wallet"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/database/testdb"
	"github.com/kegryn/kegryn/server/internal/runtime/authorization"
	"github.com/kegryn/kegryn/server/internal/runtime/sessions"
	"github.com/kegryn/kegryn/server/internal/runtime/tools"
)

type brokenSigner struct{}

func (brokenSigner) Sign(context.Context, authorization.Claims) (string, error) {
	return "", errors.New("signing unavailable")
}

func TestLiveCharging(t *testing.T) {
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
	policy := entitlements.NewService(db)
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
	newSession := func() (sqlc.RuntimeSession, sessions.Session) {
		call, err := q.CreateCall(ctx, sqlc.CreateCallParams{
			OrganizationID: org,
			Direction:      "inbound",
			State:          "answered",
			FromUri:        "a",
			ToUri:          "b",
		})
		must(err)
		row, err := repo.Create(ctx, org, call.ID, agent.ID)
		must(err)
		s := sessions.Session{
			ID:                row.ID.String(),
			OrganizationID:    org.String(),
			Generation:        row.Generation,
			RuntimeInstanceID: worker.String(),
		}
		return row, s
	}
	row, s := newSession()
	if err = repo.Admit(ctx, s, policy); !errors.Is(err, wallet.ErrFunds) {
		t.Fatalf("empty wallet admission %v", err)
	}
	_, err = q.EnsureBillingAccount(ctx, sqlc.EnsureBillingAccountParams{OrganizationID: org})
	must(err)
	_, err = q.CreateBillingCreditBalance(ctx, sqlc.CreateBillingCreditBalanceParams{OrganizationID: org})
	must(err)
	add := func(n int64) {
		_, err = q.AddBillingCredits(ctx, sqlc.AddBillingCreditsParams{OrganizationID: org, Prepaid: n})
		must(err)
	}
	balance := func() int64 {
		b, err := q.GetBillingCreditBalance(ctx, sqlc.GetBillingCreditBalanceParams{OrganizationID: org})
		must(err)
		return b.PrepaidMicros
	}
	setLimit := func(amount int64) {
		must(q.ConfigureBillingWallet(ctx, sqlc.ConfigureBillingWalletParams{OrganizationID: org, UsageLimitMicros: &amount}))
	}
	add(15000)
	setLimit(14999)
	if err = repo.Admit(ctx, s, policy); !errors.Is(err, wallet.ErrFunds) {
		t.Fatal("admission exceeded monthly cap", err)
	}
	setLimit(15000)
	must(repo.Admit(ctx, s, policy))
	must(repo.Transition(ctx, s, "starting", "active"))
	if balance() != 0 {
		t.Fatal("missing hold")
	}
	keys, err := authorization.NewKeys()
	must(err)
	service := authorization.NewService(db, usage.NewService(wallet.NewService(policy)), keys, policy)
	digest := sha256.Sum256([]byte("{}"))
	req := authorization.Request{
		OrganizationID: org, SessionID: row.ID, InstanceID: worker, CallID: row.CallID,
		AgentID: agent.ID, Generation: uint64(row.Generation), ToolName: "call_status",
		Operation: "read", TaskID: "task", ArgumentsDigest: digest[:],
	}
	if _, err = service.Authorize(ctx, req); !errors.Is(err, wallet.ErrFunds) {
		t.Fatal("token used held funds", err)
	}
	add(1000)
	if _, err = service.Authorize(ctx, req); !errors.Is(err, wallet.ErrFunds) {
		t.Fatal("token consumed reserved budget", err)
	}
	setLimit(16000)
	broken := authorization.NewService(db, usage.NewService(wallet.NewService(policy)), brokenSigner{}, policy)
	if _, err = broken.Authorize(ctx, req); err == nil || balance() != 1000 {
		t.Fatal("failed signing committed a debit")
	}
	grant, err := service.Authorize(ctx, req)
	must(err)
	_, err = keys.Verify(ctx, grant.Token)
	must(err)
	gateway := tools.NewGateway(q, keys, policy)
	execution := tools.Execution{
		InstanceID: worker,
		SessionID:  row.ID,
		TaskID:     req.TaskID,
		Token:      grant.Token,
		Arguments:  []byte("{}"),
	}
	_, err = gateway.Execute(ctx, execution)
	must(err)
	if _, err = gateway.Execute(ctx, execution); !errors.Is(err, authorization.ErrDenied) {
		t.Fatal("consumed twice", err)
	}
	if _, err = service.Authorize(ctx, req); !errors.Is(err, authorization.ErrDenied) {
		t.Fatalf("task replay: %v", err)
	}
	if balance() != 0 {
		t.Fatal("token was not debited")
	}
	add(5000)
	req.TaskID = "over-budget"
	if _, err = service.Authorize(ctx, req); !errors.Is(err, wallet.ErrFunds) {
		t.Fatal("token exceeded monthly cap", err)
	}
	setLimit(0)
	renew := sqlc.RenewRuntimeSessionParams{SessionID: row.ID, Generation: row.Generation, InstanceID: worker}
	time.Sleep(1050 * time.Millisecond)
	must(sessions.Renew(ctx, db, renew))
	if balance() >= 5000 {
		t.Fatal("no per-second debit")
	}
	must(repo.Transition(ctx, s, "active", "stopping"))
	must(repo.Transition(ctx, s, "stopping", "completed"))
	done, err := q.GetRuntimeSession(ctx, sqlc.GetRuntimeSessionParams{OrganizationID: org, ID: row.ID})
	must(err)
	seconds := int64((done.EndedAt.Time.Sub(done.StartedAt.Time) + time.Second - 1) / time.Second)
	if balance() != 20000-seconds*500 {
		t.Fatal("incorrect final settlement", balance(), seconds)
	}

	// A worker disappearing before activation never earns a runtime charge.
	before := balance()
	abandoned, pending := newSession()
	must(repo.Admit(ctx, pending, policy))
	_, err = q.MarkCallCompleted(ctx, sqlc.MarkCallCompletedParams{OrganizationID: org, ID: abandoned.CallID})
	must(err)
	job := sessions.NewRecoveryJob(db, q)
	for range 2 {
		must(job.Run(ctx, sqlc.ListRuntimeRecoveryCandidatesParams{BatchSize: 10}))
	}
	if balance() != before {
		t.Fatal("abandoned hold was not released exactly once", balance())
	}

	// Leave precisely one lease available. Concurrent admissions must not
	// both succeed even though Developer has room for two calls.
	must(q.DebitBillingCredits(ctx, sqlc.DebitBillingCreditsParams{OrganizationID: org, Prepaid: before - 15000}))
	type result struct {
		row     sqlc.RuntimeSession
		session sessions.Session
		err     error
	}
	results := make(chan result, 2)
	for range 2 {
		candidate, pending := newSession()
		go func() { results <- result{candidate, pending, repo.Admit(ctx, pending, policy)} }()
	}
	winner, loser := <-results, <-results
	if winner.err != nil {
		winner, loser = loser, winner
	}
	must(winner.err)
	if !errors.Is(loser.err, wallet.ErrFunds) {
		t.Fatal("double reservation", loser.err)
	}
	must(repo.Transition(ctx, winner.session, "starting", "active"))
	time.Sleep(1050 * time.Millisecond)
	renew.SessionID = winner.row.ID
	if err = sessions.Renew(ctx, db, renew); !errors.Is(err, wallet.ErrFunds) {
		t.Fatal("expected exhausted renewal", err)
	}
	failed, err := q.GetRuntimeSession(ctx, sqlc.GetRuntimeSessionParams{OrganizationID: org, ID: winner.row.ID})
	must(err)
	seconds = int64((failed.EndedAt.Time.Sub(failed.StartedAt.Time) + time.Second - 1) / time.Second)
	if failed.State != "failed" || failed.Generation <= renew.Generation || balance() != 15000-seconds*500 {
		t.Fatal("unfunded worker not fenced and settled", failed.State, balance())
	}

	// Exercise real database lease expiry without changing the database clock.
	if !testing.Short() {
		add(20000)
		before = balance()
		lost, session := newSession()
		must(repo.Admit(ctx, session, policy))
		must(repo.Transition(ctx, session, "starting", "active"))
		time.Sleep(1100 * time.Millisecond)
		renew.SessionID = lost.ID
		must(sessions.Renew(ctx, db, renew))
		last, err := q.GetRuntimeSession(ctx, sqlc.GetRuntimeSessionParams{OrganizationID: org, ID: lost.ID})
		must(err)
		seconds = int64((last.UpdatedAt.Time.Sub(last.StartedAt.Time) + time.Second - 1) / time.Second)
		time.Sleep(31 * time.Second)
		must(job.Run(ctx, sqlc.ListRuntimeRecoveryCandidatesParams{BatchSize: 10}))
		if balance() != before-seconds*500 {
			t.Fatalf("expected %d confirmed seconds after crash, debit %d", seconds, before-balance())
		}
	}

	// Contract rates apply to both the hold and each newly authorized task.
	permissions := tools.NewService(tools.NewRepository(db, q), policy)
	enabled, ttl := true, int32(5)
	setting := tools.SetPermissionRequest{Enabled: &enabled, TokenTTLSeconds: &ttl}
	if permissions.Set(ctx, org, agent.ID, tools.CallStatus, setting) == nil {
		t.Fatal("Developer configured custom policy")
	}
	_, err = q.CreateBillingContract(ctx, sqlc.CreateBillingContractParams{
		OrganizationID: org, StartsAt: pgtype.Timestamptz{Time: time.Now().Add(-time.Hour), Valid: true},
		EndsAt:          pgtype.Timestamptz{Time: time.Now().Add(time.Hour), Valid: true},
		ConcurrentCalls: 250, Seats: 20, RetentionDays: 60, RuntimeSecondMicros: 400, AuthorizationTokenMicros: 800})
	must(err)
	must(permissions.Set(ctx, org, agent.ID, tools.CallStatus, setting))
	bindings, err := permissions.List(ctx, org, agent.ID)
	must(err)
	if len(bindings) != 1 || bindings[0].TokenTTLSeconds == nil || *bindings[0].TokenTTLSeconds != 5 {
		t.Fatal("missing policy")
	}
	add(20000)
	before = balance()
	contractRow, contractSession := newSession()
	must(repo.Admit(ctx, contractSession, policy))
	must(repo.Transition(ctx, contractSession, "starting", "active"))
	if balance() != before-12000 {
		t.Fatal("incorrect contract hold")
	}
	req.SessionID, req.CallID, req.Generation, req.TaskID = contractRow.ID, contractRow.CallID, uint64(contractRow.Generation), "contract"
	grant, err = service.Authorize(ctx, req)
	must(err)
	if time.Until(grant.ExpiresAt) > 6*time.Second || balance() != before-12800 {
		t.Fatal("incorrect custom TTL or price")
	}
	execution.SessionID, execution.TaskID, execution.Token = req.SessionID, req.TaskID, grant.Token
	ttl = 3
	must(permissions.Set(ctx, org, agent.ID, tools.CallStatus, setting))
	if _, err = gateway.Execute(ctx, execution); !errors.Is(err, authorization.ErrDenied) {
		t.Fatal("stale policy accepted", err)
	}
	must(repo.Transition(ctx, contractSession, "active", "stopping"))
	must(repo.Transition(ctx, contractSession, "stopping", "completed"))
	done, err = q.GetRuntimeSession(ctx, sqlc.GetRuntimeSessionParams{OrganizationID: org, ID: contractRow.ID})
	must(err)
	seconds = int64((done.EndedAt.Time.Sub(done.StartedAt.Time) + time.Second - 1) / time.Second)
	if balance() != before-800-seconds*400 {
		t.Fatal("contract settlement mismatch")
	}
}
