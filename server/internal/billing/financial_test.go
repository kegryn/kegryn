package billing_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/billing"
	"github.com/kegryn/kegryn/server/internal/billing/admission"
	"github.com/kegryn/kegryn/server/internal/billing/automation"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/billing/wallet"
	"github.com/kegryn/kegryn/server/internal/billing/webhooks"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/database/testdb"
	"github.com/kegryn/kegryn/server/internal/notifications/alerts"
	"github.com/kegryn/kegryn/server/internal/platform/email"
	"github.com/kegryn/kegryn/server/internal/runtime/sessions"
	"github.com/kegryn/kegryn/server/internal/security/encryption"
)

const hold = 30 * plans.RuntimeSecondMicros

type account struct {
	db          *pgxpool.Pool
	org, worker uuid.UUID
}

func setup(t *testing.T, credit int64) account {
	t.Helper()
	dsn := os.Getenv("BILLING_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set BILLING_TEST_DATABASE_URL for PostgreSQL billing tests")
	}
	a := account{testdb.Open(t, dsn, "../../migrations"), uuid.New(), uuid.New()}
	a.exec(t, `INSERT INTO organizations(id, name) VALUES ($1, 'Test')`, a.org)
	a.exec(t, `
	    INSERT INTO billing_accounts(organization_id, paddle_customer_id) VALUES ($1, 'ctm_test')
	`, a.org)
	a.exec(t, `INSERT INTO billing_wallets(organization_id, prepaid_micros) VALUES ($1, $2)`, a.org, credit)
	a.exec(t, `
	    INSERT INTO billing_ledger(organization_id, bucket, kind, amount_micros, idempotency_key)
	    VALUES ($1, 'prepaid', 'topup', $2, 'seed')
	`, a.org, credit)
	a.exec(t, `INSERT INTO runtime_instances(id, identity, endpoint) VALUES ($1, 'worker', 'localhost')`, a.worker)
	a.exec(t, `INSERT INTO agents(organization_id, name, instructions) VALUES ($1, 'Agent', 'test')`, a.org)
	return a
}

func (a account) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := a.db.Exec(t.Context(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func (a account) pending(t *testing.T) sessions.Session {
	t.Helper()
	id := uuid.New()
	a.exec(t, `
	    INSERT INTO calls(id, organization_id, direction, from_uri, to_uri, state)
	    VALUES ($1, $2, 'outbound', 'sip:alice', 'sip:bob', 'active')
	`, id, a.org)
	a.exec(t, `
	    INSERT INTO runtime_sessions(id, organization_id, call_id, agent_id, instructions, model_configuration)
	    SELECT $1, organization_id, $1, id, 'test', '{}' FROM agents
	`, id)
	return sessions.Session{
		ID:                id.String(),
		CallID:            id.String(),
		OrganizationID:    a.org.String(),
		RuntimeInstanceID: a.worker.String(),
		Generation:        1,
	}
}

func (a account) check(t *testing.T, free, debt, held, spent int64) {
	t.Helper()
	var b, d, h, s int64
	err := a.db.QueryRow(t.Context(), `
	    SELECT prepaid_micros, prepaid_debt,
	    (SELECT COALESCE(sum(prepaid_micros), 0) FROM billing_reservations), spent_micros
	    FROM billing_wallets
	`).Scan(&b, &d, &h, &s)
	if err != nil {
		t.Fatal(err)
	}
	if b != free || d != debt || h != held || s != spent {
		t.Fatalf("free/debt/held/spent = %d/%d/%d/%d, want %d/%d/%d/%d", b, d, h, s, free, debt, held, spent)
	}
	delta, err := sqlc.New(a.db).ReconcileBillingLedger(t.Context(), sqlc.ReconcileBillingLedgerParams{
		OrganizationID: a.org,
	})
	if err != nil || delta.PrepaidDelta != 0 || delta.MonthlyDelta != 0 {
		t.Fatalf("ledger mismatch %+v: %v", delta, err)
	}
}

// Release all contenders together and bound waits for locks.
func compete(t *testing.T, n int, fn func(context.Context, int) error) []error {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	start := make(chan struct{})
	var ready, done sync.WaitGroup
	results := make([]error, n)
	ready.Add(n)
	for i := range n {
		done.Go(func() {
			ready.Done()
			<-start
			results[i] = fn(ctx, i)
		})
	}
	ready.Wait()
	close(start)
	done.Wait()
	return results
}

func TestConcurrentAdmission(t *testing.T) {
	for _, tc := range []struct {
		name          string
		credit, limit int64
		want          int
		rejected      error
	}{
		{"last funded lease", 2*hold - 1, 0, 1, wallet.ErrFunds},
		{"developer concurrency cap", 10 * hold, 0, 2, entitlements.ErrCallLimit},
		{"monthly spending cap", 10 * hold, hold, 1, wallet.ErrFunds},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := setup(t, tc.credit)
			a.exec(t, "UPDATE billing_wallets SET usage_limit_micros=$1", tc.limit)
			repo := sessions.NewRepository(a.db, sqlc.New(a.db))
			policy := entitlements.NewService(a.db)
			var calls [10]sessions.Session
			for i := range calls {
				calls[i] = a.pending(t)
			}
			results := compete(t, len(calls), func(ctx context.Context, i int) error {
				return repo.Admit(ctx, calls[i], policy)
			})
			accepted := 0
			for _, err := range results {
				if err == nil {
					accepted++
				} else if !errors.Is(err, tc.rejected) {
					t.Fatal(err)
				}
			}
			var starting, reserved int
			err := a.db.QueryRow(t.Context(), `
			    SELECT count(*), count(r.call_id) FROM runtime_sessions s
			    LEFT JOIN billing_reservations r USING (call_id) WHERE s.state = 'starting'
			`).Scan(&starting, &reserved)
			if err != nil || accepted != tc.want || starting != tc.want || reserved != tc.want {
				t.Fatalf("accepted=%d starting=%d reserved=%d want=%d: %v", accepted, starting, reserved, tc.want, err)
			}
			held := int64(tc.want) * hold
			a.check(t, tc.credit-held, 0, held, 0)
		})
	}
}

func mustSucceed(t *testing.T, results []error) {
	t.Helper()
	for _, err := range results {
		if err != nil {
			t.Fatal(err)
		}
	}
}

func (a account) session(t *testing.T, id uuid.UUID) sqlc.RuntimeSession {
	t.Helper()
	row, err := sqlc.New(a.db).GetRuntimeSession(t.Context(), sqlc.GetRuntimeSessionParams{
		ID: id, OrganizationID: a.org,
	})
	if err != nil {
		t.Fatal(err)
	}
	return row
}

func (a account) settle(t *testing.T, row sqlc.RuntimeSession) {
	t.Helper()
	mustSucceed(t, compete(t, 8, func(ctx context.Context, _ int) error {
		return pgx.BeginFunc(ctx, a.db, func(tx pgx.Tx) error { return admission.Transition(ctx, tx, row) })
	}))
}

// Exercise the wallet without the organization capacity lock serializing requests.
func TestConcurrentReservations(t *testing.T) {
	const credit = 2*hold - 1
	a := setup(t, credit)
	var rows [8]sqlc.RuntimeSession
	for i := range rows {
		call := a.pending(t)
		rows[i] = a.session(t, uuid.MustParse(call.ID))
		rows[i].State = "starting"
	}
	results := compete(t, len(rows), func(ctx context.Context, i int) error {
		return pgx.BeginFunc(ctx, a.db, func(tx pgx.Tx) error {
			return admission.Transition(ctx, tx, rows[i])
		})
	})
	winner := -1
	for i, err := range results {
		if errors.Is(err, wallet.ErrFunds) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if winner != -1 {
			t.Fatal("same credits reserved twice")
		}
		winner = i
	}
	if winner == -1 {
		t.Fatal("no funded reservation")
	}
	a.check(t, credit-hold, 0, hold, 0)

	// Replay the same terminal event concurrently while its hold is still live.
	row := rows[winner]
	row.State = "completed"
	row.StartedAt = row.CreatedAt
	row.EndedAt = row.StartedAt
	row.EndedAt.Time = row.StartedAt.Time.Add(1500 * time.Millisecond)
	a.settle(t, row)
	cost := 2 * plans.RuntimeSecondMicros
	a.check(t, credit-cost, 0, 0, cost)
}

func TestWorkerCrashRecovery(t *testing.T) {
	a := setup(t, hold)
	id := uuid.New()
	a.exec(t, `
	    INSERT INTO calls(id, organization_id, direction, from_uri, to_uri, state)
	    VALUES ($1, $2, 'outbound', 'sip:alice', 'sip:bob', 'active')
	`, id, a.org)
	// Last confirmed heartbeat was 2.25 seconds into the call, a minute ago.
	a.exec(t, `
	    INSERT INTO runtime_sessions (
	       id, organization_id, call_id, agent_id, instructions, model_configuration,
	       state, runtime_instance_id, started_at, updated_at
	    )
	    SELECT $1, organization_id, $1, id, 'test', '{}', 'active', $2,
	       now() - interval '62.25 seconds', now() - interval '60 seconds'
	    FROM agents
	`, id, a.worker)
	row := a.session(t, id)
	row.State = "starting"
	ctx := t.Context()
	err := pgx.BeginFunc(ctx, a.db, func(tx pgx.Tx) error {
		return admission.Transition(ctx, tx, row)
	})
	if err != nil {
		t.Fatal(err)
	}
	a.check(t, 0, 0, hold, 0)
	job := sessions.NewRecoveryJob(a.db, sqlc.New(a.db))
	mustSucceed(t, compete(t, 5, func(ctx context.Context, _ int) error {
		return job.Run(ctx, sqlc.ListRuntimeRecoveryCandidatesParams{BatchSize: 100})
	}))
	terminal := a.session(t, id)
	if terminal.Generation != 2 || terminal.State != "failed" || !terminal.EndedAt.Time.Equal(row.UpdatedAt.Time) {
		t.Fatal("worker was not fenced at its last heartbeat")
	}
	cost := 3 * plans.RuntimeSecondMicros
	a.check(t, hold-cost, 0, 0, cost)
	a.settle(t, terminal)
	a.check(t, hold-cost, 0, 0, cost)
	var rows int
	err = a.db.QueryRow(ctx, "SELECT count(*) FROM billing_usage").Scan(&rows)
	if err != nil || rows != 1 {
		t.Fatalf("usage rows=%d: %v", rows, err)
	}
}

func TestProviderReversalDuringCall(t *testing.T) {
	for _, action := range []string{"refund", "chargeback"} {
		t.Run(action, func(t *testing.T) {
			const credit = 10_000_000
			a := setup(t, credit)
			a.exec(t, `
			    INSERT INTO billing_funding(transaction_id, organization_id, customer_id, total_cents, granted_micros)
			    VALUES ('txn_test', $1, 'ctm_test', 1000, $2)
			`, a.org, credit)
			call := a.pending(t)
			repo := sessions.NewRepository(a.db, sqlc.New(a.db))
			policy := entitlements.NewService(a.db)
			ctx := t.Context()
			if err := repo.Admit(ctx, call, policy); err != nil {
				t.Fatal(err)
			}
			if err := repo.Transition(ctx, call, "starting", "active"); err != nil {
				t.Fatal(err)
			}
			a.check(t, credit-hold, 0, hold, 0)
			// Only simulate an externally imposed adjustment. No customer refund path.
			service := webhooks.NewService(a.db, nil, nil)
			event := webhooks.Event{ID: "evt_test", Type: "adjustment.created"}
			d := &event.Data
			d.ID, d.Customer, d.Transaction = "adj_test", "ctm_test", "txn_test"
			d.Action, d.Currency, d.Status, d.Totals.Total = action, "USD", "approved", "1000"
			d.Updated = time.Now()
			if action == "refund" {
				pending := event
				pending.ID = "evt_pending"
				pending.Data.Status = "pending_approval"
				pending.Data.Updated = d.Updated.Add(-time.Minute)
				if err := service.Process(ctx, pending); err != nil {
					t.Fatal(err)
				}
				a.check(t, credit-hold, 0, hold, 0)
				event.Type = "adjustment.updated"
			}
			mustSucceed(t, compete(t, 6, func(ctx context.Context, _ int) error {
				return service.Process(ctx, event)
			}))
			a.check(t, 0, hold, hold, 0)
			if err := repo.Admit(ctx, a.pending(t), policy); !errors.Is(err, wallet.ErrFunds) {
				t.Fatalf("new admission: %v", err)
			}
			id := uuid.MustParse(call.ID)
			a.exec(t, "UPDATE runtime_sessions SET started_at=now()-interval '1.5 seconds' WHERE id=$1", id)
			err := sessions.Renew(ctx, a.db, sqlc.RenewRuntimeSessionParams{
				SessionID: id, InstanceID: a.worker, Generation: 1,
			})
			if !errors.Is(err, wallet.ErrFunds) {
				t.Fatalf("unfunded renewal: %v", err)
			}
			row := a.session(t, id)
			if row.State != "failed" || row.Generation != 2 {
				t.Fatal("unfunded worker still active")
			}
			elapsed := row.EndedAt.Time.Sub(row.StartedAt.Time)
			seconds := int64((elapsed + time.Second - time.Nanosecond) / time.Second)
			if seconds < 2 || seconds > 30 {
				t.Fatalf("unexpected usage %d", seconds)
			}
			cost := seconds * plans.RuntimeSecondMicros
			a.check(t, 0, cost, 0, cost)
			if action == "chargeback" {
				event.ID = "evt_reversed"
				d.ID, d.Action = "adj_reverse", "chargeback_reverse"
				if err := service.Process(ctx, event); err != nil {
					t.Fatal(err)
				}
				a.check(t, credit-cost, 0, 0, cost)
			}
		})
	}
}

type rechargeRecorder struct {
	mu       sync.Mutex
	attempts []string
}

func (r *rechargeRecorder) Recharge(_ context.Context, sub, product, id string, cents int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.attempts = append(r.attempts, id)
	if sub != "sub_test" || product != "pro_topup" || cents != 1000 {
		return errors.New("wrong recharge parameters")
	}
	return nil
}

func TestConcurrentRecharge(t *testing.T) {
	a := setup(t, hold)
	a.exec(t, `
	    INSERT INTO billing_subscriptions(paddle_subscription_id, organization_id, paddle_product_id,
	    paddle_price_id, plan_code, status, period_start, period_end, provider_updated_at)
	    VALUES ('sub_test', $1, 'pro_plan', 'pri_plan', 'starter', 'active',
	       now() - interval '1 day', now() + interval '1 day', now())
	`, a.org)
	a.exec(t, `
	    UPDATE billing_wallets SET paid_subscription_id = 'sub_test', paid_price_id = 'pri_plan',
	    last_grant_end = (SELECT period_end FROM billing_subscriptions), recharge_subscription_id = 'sub_test',
	    recharge_micros = 10000000, recharge_limit_micros = 50000000
	`)
	recorder := new(rechargeRecorder)
	catalog := &plans.Catalog{TopUp: plans.Mapping{ProductID: "pro_topup"}}
	funds := wallet.NewService(entitlements.NewService(a.db))
	for range 2 {
		a.exec(t, "UPDATE billing_wallets SET checked_at=NULL")
		mustSucceed(t, compete(t, 10, func(ctx context.Context, _ int) error {
			return automation.NewService(a.db, recorder, catalog, funds).Run(ctx)
		}))
	}
	var id string
	err := a.db.QueryRow(t.Context(), "SELECT id::text FROM billing_recharges WHERE status='pending'").Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	if len(recorder.attempts) != 1 || recorder.attempts[0] != id {
		t.Fatalf("dispatches %v for claim %s", recorder.attempts, id)
	}
	a.check(t, hold, 0, 0, 0)
}

func TestBillingJobsStartAndStop(t *testing.T) {
	// A closed pool makes the first scan fail without contacting Paddle.
	db, err := pgxpool.New(t.Context(), "postgres://localhost/postgres")
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	module := billing.New(db, nil, &plans.Catalog{})
	for name, run := range map[string]func(context.Context, func(error)){
		"wallet":   module.Automation.RunReconciliation,
		"webhooks": module.Webhooks.Service.RunRecovery,
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			done := make(chan struct{})
			go func() {
				defer close(done)
				run(ctx, func(err error) {
					if err == nil {
						t.Error("expected scan error")
					}
					cancel()
				})
			}()
			select {
			case <-done:
				if ctx.Err() == nil {
					t.Fatal("job exited before reporting its first scan")
				}
			case <-time.After(3 * time.Second):
				t.Fatal("job did not scan immediately and stop on cancellation")
			}
		})
	}
}

func TestOwnerEmailAlerts(t *testing.T) {
	a := setup(t, 1_000_000)
	ctx := t.Context()
	a.exec(t, `WITH recipients AS (
 INSERT INTO users(email,email_verified_at)
 VALUES ('owner@example.com',now()),('member@example.com',now())
 RETURNING id,email)
 INSERT INTO organization_members(organization_id,user_id,role)
 SELECT $1,id,split_part(email::text,'@',1) FROM recipients`, a.org)
	a.exec(t, `UPDATE billing_wallets SET daily_limit_micros=1000000,daily_spent_micros=800000`)
	cipher, err := encryption.New(strings.Repeat("A", 43))
	if err != nil {
		t.Fatal(err)
	}
	notices := alerts.New(email.NewService(cipher), "https://console.example.com")
	module := billing.New(a.db, nil, &plans.Catalog{})
	module.Automation.Alerts = notices
	module.Webhooks.Service.Alerts = notices
	scan := func() {
		a.exec(t, "UPDATE billing_wallets SET checked_at=NULL")
		mustSucceed(t, compete(t, 4, func(ctx context.Context, _ int) error { return module.Automation.Run(ctx) }))
	}
	scan()
	scan()
	a.exec(t, "UPDATE billing_wallets SET daily_spent_micros=daily_limit_micros")
	scan()
	a.exec(t, `INSERT INTO billing_topups(transaction_id,organization_id,request_id,amount_micros,product_id,price_id)
 VALUES('txn_credit',$1,gen_random_uuid(),10000000,'pro_credit','pri_credit')`, a.org)
	var e webhooks.Event
	err = json.Unmarshal([]byte(`{"event_id":"evt_one","event_type":"transaction.completed","data":{
 "id":"txn_credit","customer_id":"ctm_test","status":"completed","currency_code":"USD",
 "items":[{"quantity":10,"price":{"id":"pri_credit","product_id":"pro_credit"}}],
 "details":{"totals":{"subtotal":"1000","total":"1000","discount":"0","credit":"0"}}}}`), &e)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"evt_one", "evt_one", "evt_two"} {
		e.ID = id
		if err := module.Webhooks.Service.Process(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	var got string
	err = a.db.QueryRow(ctx, `SELECT string_agg(recipient||':'||template,',' ORDER BY template) FROM email_deliveries`).Scan(&got)
	if err != nil || got != "owner@example.com:credits-added,owner@example.com:low-balance,owner@example.com:spending-limit,owner@example.com:spending-warning" {
		t.Fatalf("unexpected deliveries %q (%v)", got, err)
	}
}
