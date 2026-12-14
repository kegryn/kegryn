package webhooks

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	sdk "github.com/PaddleHQ/paddle-go-sdk/v6"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/billing/admission"
	"github.com/kegryn/kegryn/server/internal/billing/checkout"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/billing/subscriptions"
	"github.com/kegryn/kegryn/server/internal/billing/usage"
)

type fakePaddle struct{ created int }

func (p *fakePaddle) CreateTransaction(ctx context.Context, _ *sdk.CreateTransactionRequest) (*sdk.Transaction, error) {
	p.created++
	return p.GetTransaction(ctx, nil)
}

func (*fakePaddle) GetTransaction(context.Context, *sdk.GetTransactionRequest) (*sdk.Transaction, error) {
	link := "https://example.org/checkout"
	return &sdk.Transaction{ID: "txn_1", Status: "draft", Checkout: &sdk.TransactionCheckout{URL: &link}}, nil
}

func TestBillingFlow(t *testing.T) {
	dsn := os.Getenv("BILLING_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set BILLING_TEST_DATABASE_URL to a disposable PostgreSQL database")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig(dsn)
	must(err)
	schema := "test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	cfg.ConnConfig.RuntimeParams["search_path"] = schema + ",public"
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	must(err)
	defer db.Close()
	_, err = db.Exec(ctx, "CREATE SCHEMA "+schema)
	must(err)
	defer db.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
	files, err := filepath.Glob("../../../migrations/*.sql")
	must(err)
	for _, path := range files {
		data, err := os.ReadFile(path)
		must(err)
		_, err = db.Exec(ctx, string(data))
		must(err)
	}
	var org, call uuid.UUID
	must(db.QueryRow(ctx, "INSERT INTO organizations(name) VALUES('billing-test') RETURNING id").Scan(&org))
	a, b := strings.Repeat("a", 26), strings.Repeat("b", 26)
	cat, err := plans.NewCatalog(plans.CatalogConfig{StarterProductID: "pro_" + a, StarterPriceID: "pri_" + a, GrowthProductID: "pro_" + b, GrowthPriceID: "pri_" + b})
	must(err)
	provider := &fakePaddle{}
	c := checkout.Service{DB: db, Catalog: cat, Provider: provider}
	for range 2 {
		_, err = c.Create(ctx, org, checkout.Request{Plan: plans.Starter})
		must(err)
	}
	if provider.created != 1 {
		t.Fatal("duplicate checkout")
	}
	s := Service{DB: db, Catalog: cat}
	now := time.Now().UTC().Truncate(time.Second)
	period := &subscriptions.Period{Start: now.Add(-time.Hour), End: now.Add(24 * time.Hour)}
	item := subscriptions.Item{Quantity: 1}
	item.Price.ID = "pri_" + a
	item.Price.Product = "pro_" + a
	data := subscriptions.Data{ID: "sub_1", Transaction: "txn_1", Customer: "ctm_1", Updated: now, Current: period, Status: "active", Items: []subscriptions.Item{item}}
	paid := Event{ID: "evt_payment", Type: "transaction.completed", Data: subscriptions.Data{ID: "txn_1", Customer: data.Customer, Subscription: data.ID, Paid: period, Items: data.Items, Status: "completed", Origin: "api"}}
	if s.Process(ctx, paid) == nil {
		t.Fatal("credited unbound payment")
	}
	must(s.Process(ctx, Event{ID: "evt_sub", Type: "subscription.created", Data: data}))
	checkPlan := func(code plans.Code) {
		t.Helper()
		p, err := entitlements.Resolve(ctx, db, org, now)
		must(err)
		if p.Code != code {
			t.Fatalf("expected %s, got %s", code, p.Code)
		}
	}
	checkPlan(plans.Developer)
	results := make(chan error, 8)
	for range cap(results) {
		go func() { results <- s.Process(ctx, paid) }()
	}
	for range cap(results) {
		must(<-results)
	}
	paid.ID = "evt_duplicate_payment"
	must(s.Process(ctx, paid))
	checkPlan(plans.Starter)
	must(db.QueryRow(ctx, "INSERT INTO calls(organization_id,direction,from_uri,to_uri) VALUES($1,'inbound','a','b') RETURNING id", org).Scan(&call))
	must(pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		_, err := admission.Reserve(ctx, tx, admission.Request{OrganizationID: org, CallID: call, Seconds: 60})
		return err
	}))
	r := usage.Record{OrganizationID: org, CallID: call, Source: "interval1", Quantity: 10, Meter: "runtime_second", Occurred: now}
	must(usage.Consume(ctx, db, r))
	must(usage.Consume(ctx, db, r))
	var remaining, total int64
	must(db.QueryRow(ctx, "SELECT monthly_micros,(SELECT sum(amount_micros) FROM billing_ledger_entries WHERE organization_id=$1) FROM billing_credit_balances WHERE organization_id=$1", org).Scan(&remaining, &total))
	if remaining != 49995000 || total != remaining {
		t.Fatalf("balance %d, ledger %d", remaining, total)
	}
	data.Status = "paused"
	data.Updated = now.Add(time.Minute)
	data.Current = nil
	must(s.Process(ctx, Event{ID: "evt_pause", Type: "subscription.paused", Data: data}))
	checkPlan(plans.Developer)
	data.Status = "active"
	data.Updated = now
	data.Current = period
	must(s.Process(ctx, Event{ID: "evt_stale", Type: "subscription.updated", Data: data}))
	checkPlan(plans.Developer)
	// Paid features and unused monthly funds are suspended while paused.
	r = usage.Record{OrganizationID: org, Source: "task1", Meter: "authorization_token", Quantity: 1, Occurred: now}
	if usage.Consume(ctx, db, r) == nil {
		t.Fatal("charged monthly credits while paused")
	}
	_, err = db.Exec(ctx, "UPDATE billing_credit_balances SET prepaid_micros=10000000 WHERE organization_id=$1", org)
	must(err)
	must(usage.Consume(ctx, db, r))
	// Concurrent requests share the same two PAYG slots.
	var calls []uuid.UUID
	for range 4 {
		var id uuid.UUID
		must(db.QueryRow(ctx, "INSERT INTO calls(organization_id,direction,from_uri,to_uri) VALUES($1,'inbound','a','b') RETURNING id", org).Scan(&id))
		calls = append(calls, id)
	}
	for _, id := range calls {
		go func() {
			results <- pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
				_, err := admission.Reserve(ctx, tx, admission.Request{OrganizationID: org, CallID: id, Seconds: 60})
				return err
			})
		}()
	}
	admitted := 0
	for range calls {
		err := <-results
		if err == nil {
			admitted++
		} else if err != admission.ErrLimit {
			t.Fatal(err)
		}
	}
	if admitted != 2 {
		t.Fatalf("admitted %d, expected 2", admitted)
	}
}
