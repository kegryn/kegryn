package billing

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	sdk "github.com/PaddleHQ/paddle-go-sdk/v6"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/billing/admission"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/billing/subscriptions"
	"github.com/kegryn/kegryn/server/internal/billing/usage"
	"github.com/kegryn/kegryn/server/internal/billing/webhooks"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/database/testdb"
	"github.com/kegryn/kegryn/server/internal/governance/retention"
	"github.com/kegryn/kegryn/server/internal/integrations/paddle"
	"github.com/kegryn/kegryn/server/internal/tenancy/members"
)

func testPaddle(t *testing.T, price string) (*paddle.Client, *atomic.Int32) {
	t.Helper()
	var created atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "POST /transactions":
			created.Add(1)
			var payload struct {
				Items []struct {
					PriceID  string `json:"price_id"`
					Quantity int
				}
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || len(payload.Items) != 1 || payload.Items[0].Quantity != 1 || payload.Items[0].PriceID != price {
				t.Error("unexpected catalog transaction request")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
		case "GET /transactions/txn_1":
		default:
			t.Errorf("unexpected Paddle request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data":{"id":"txn_1","status":"draft","checkout":{"url":"https://example.org/checkout"}}}`)
	}))
	t.Cleanup(server.Close)
	client, err := paddle.NewClient(paddle.Config{
		Environment:   "sandbox",
		APIKey:        "test",
		WebhookSecret: "secret",
	})
	if err != nil {
		t.Fatal(err)
	}
	client.SDK, err = sdk.New("test", sdk.WithBaseURL(server.URL), sdk.WithClient(server.Client()))
	if err != nil {
		t.Fatal(err)
	}
	return client, &created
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
	db := testdb.Open(t, dsn, "../../migrations")
	q := sqlc.New(db)
	newUser := func() uuid.UUID {
		t.Helper()
		id := uuid.NewString()
		u, err := q.ResolveBFFIdentityUser(ctx, sqlc.ResolveBFFIdentityUserParams{
			IdentityIssuer: "test", IdentitySubject: id, Email: id + "@example.com",
		})
		must(err)
		return u.ID
	}
	owner := newUser()
	organization, err := q.CreateOrganizationWithOwner(ctx, sqlc.CreateOrganizationWithOwnerParams{Name: "billing-test", UserID: owner})
	must(err)
	org := organization.ID
	newCall := func() uuid.UUID {
		t.Helper()
		row, err := q.CreateCall(ctx, sqlc.CreateCallParams{
			OrganizationID: org,
			Direction:      "inbound",
			State:          "initiating",
			FromUri:        "a",
			ToUri:          "b",
		})
		must(err)
		return row.ID
	}
	a, b := strings.Repeat("a", 26), strings.Repeat("b", 26)
	cat, err := plans.NewCatalog(plans.CatalogConfig{
		StarterProductID: "pro_" + a,
		StarterPriceID:   "pri_" + a,
		GrowthProductID:  "pro_" + b,
		GrowthPriceID:    "pri_" + b,
	})
	must(err)
	client, created := testPaddle(t, "pri_"+a)
	module := New(db, client, cat)
	router := chi.NewRouter()
	router.Route("/v1", func(api chi.Router) {
		RegisterRoutes(router, api, module, func(resource string) func(http.Handler) http.Handler {
			if resource != "billing" {
				t.Fatal(resource)
			}
			return func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.Header.Get("Authorization") == "" {
						w.WriteHeader(http.StatusUnauthorized)
						return
					}
					next.ServeHTTP(w, r)
				})
			}
		})
	})
	for _, want := range []int{401, 201, 201} {
		req := httptest.NewRequest("POST", "/v1/organizations/"+org.String()+"/billing/checkout", strings.NewReader(`{"plan":"starter"}`))
		req.Header.Set("Content-Type", "application/json")
		if want == 201 {
			req.Header.Set("Authorization", "test")
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("checkout returned %d: %s", w.Code, w.Body.String())
		}
	}
	if created.Load() != 1 {
		t.Fatal("duplicate checkout")
	}
	deliver := func(e webhooks.Event) error {
		body, err := json.Marshal(e)
		if err != nil {
			return err
		}
		ts := time.Now().Unix()
		mac := hmac.New(sha256.New, []byte("secret"))
		fmt.Fprintf(mac, "%d:%s", ts, body)
		req := httptest.NewRequest("POST", "/v1/webhooks/paddle", strings.NewReader(string(body)))
		req.Header.Set("Paddle-Signature", fmt.Sprintf("ts=%d;h1=%x", ts, mac.Sum(nil)))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			return fmt.Errorf("event %s returned %d", e.ID, w.Code)
		}
		return nil
	}
	now := time.Now().UTC().Truncate(time.Second)
	period := &subscriptions.Period{Start: now.Add(-time.Hour), End: now.Add(24 * time.Hour)}
	item := subscriptions.Item{Quantity: 1}
	item.Price.ID = "pri_" + a
	item.Price.Product = "pro_" + a
	data := subscriptions.Data{
		ID:          "sub_1",
		Transaction: "txn_1",
		Customer:    "ctm_1",
		Updated:     now,
		Current:     period,
		Status:      "active",
		Items:       []subscriptions.Item{item},
	}
	paid := webhooks.Event{
		ID:   "evt_payment",
		Type: "transaction.completed",
		Data: subscriptions.Data{ID: "txn_1",
			Customer:     data.Customer,
			Subscription: data.ID,
			Paid:         period,
			Items:        data.Items,
			Status:       "completed",
			Origin:       "api"},
	}
	if deliver(paid) == nil {
		t.Fatal("credited unbound payment")
	}
	must(deliver(webhooks.Event{ID: "evt_sub", Type: "subscription.created", Data: data}))
	checkPlan := func(code plans.Code) {
		t.Helper()
		p, err := module.Entitlements.Resolve(ctx, org, now)
		must(err)
		if p.Code != code {
			t.Fatalf("expected %s, got %s", code, p.Code)
		}
	}
	checkPlan(plans.Developer)
	results := make(chan error, 8)
	for range cap(results) {
		go func() { results <- deliver(paid) }()
	}
	for range cap(results) {
		must(<-results)
	}
	paid.ID = "evt_duplicate_payment"
	must(deliver(paid))
	checkPlan(plans.Starter)
	policy := entitlements.NewPolicy(module.Entitlements, true)
	must(policy.CheckStorage(ctx, org))
	custom, err := policy.CustomTokenPolicies(ctx, org)
	must(err)
	if custom {
		t.Fatal("Starter cannot use custom tool policies")
	}
	logPolicy := retention.NewService(retention.NewRepository(q), policy)
	_, err = logPolicy.Upsert(ctx, org, retention.ResourceConversations, retention.UpsertRequest{
		Enabled: true, RetentionDays: 3,
	})
	must(err)
	window, err := policy.LogWindow(ctx, org)
	must(err)
	if window != 72*time.Hour {
		t.Fatal(window)
	}

	repo := members.NewRepository(db, q, policy)
	candidates := []uuid.UUID{newUser(), newUser(), newUser(), newUser()}
	for _, id := range candidates {
		go func() {
			_, err := repo.Add(ctx, sqlc.AddOrganizationMemberParams{
				OrganizationID: org, ActorUserID: owner, UserID: id, Role: "member",
			})
			results <- err
		}()
	}
	added := 0
	for range candidates {
		err := <-results
		if err == nil {
			added++
		} else if !errors.Is(err, entitlements.ErrSeatLimit) {
			t.Fatal(err)
		}
	}
	if added != 2 {
		t.Fatalf("added %d seats to owner on Starter", added)
	}

	call := newCall()
	must(pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		_, err := module.Admission.Reserve(ctx, tx, admission.Request{
			OrganizationID: org,
			CallID:         call,
			Seconds:        60,
		})
		return err
	}))
	r := usage.Record{
		OrganizationID: org,
		CallID:         call,
		Source:         "interval1",
		Quantity:       10,
		Meter:          "runtime_second",
		Occurred:       now,
	}
	// A caller that fails after settlement must be able to retry the same interval.
	abort := errors.New("caller aborted")
	err = pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if err := module.Usage.Settle(ctx, tx, r); err != nil {
			return err
		}
		return abort
	})
	if !errors.Is(err, abort) {
		t.Fatalf("rollback: %v", err)
	}
	before, err := q.GetBillingCreditBalance(ctx, sqlc.GetBillingCreditBalanceParams{OrganizationID: org})
	must(err)
	if before.MonthlyMicros != 50_000_000 {
		t.Fatalf("rolled back settlement changed balance to %d", before.MonthlyMicros)
	}
	must(module.Usage.Consume(ctx, r))
	must(module.Usage.Consume(ctx, r))
	balance, err := q.GetBillingCreditBalance(ctx, sqlc.GetBillingCreditBalanceParams{OrganizationID: org})
	must(err)
	entries, err := q.ListBillingLedgerEntries(ctx, sqlc.ListBillingLedgerEntriesParams{
		OrganizationID: org,
		PageSize:       3,
	})
	must(err)
	if len(entries) != 2 {
		t.Fatalf("expected one grant and one debit, got %d entries", len(entries))
	}
	remaining, total := balance.MonthlyMicros, entries[0].AmountMicros+entries[1].AmountMicros
	if remaining != 49995000 || total != remaining {
		t.Fatalf("balance %d, ledger %d", remaining, total)
	}
	data.Status = "paused"
	data.Updated = now.Add(time.Minute)
	data.Current = nil
	must(deliver(webhooks.Event{ID: "evt_pause", Type: "subscription.paused", Data: data}))
	checkPlan(plans.Developer)
	window, err = policy.LogWindow(ctx, org)
	must(err)
	if window != 24*time.Hour {
		t.Fatalf("downgrade kept %s", window)
	}
	data.Status = "active"
	data.Updated = now
	data.Current = period
	must(deliver(webhooks.Event{ID: "evt_stale", Type: "subscription.updated", Data: data}))
	checkPlan(plans.Developer)
	// Paid features and unused monthly funds are suspended while paused.
	r = usage.Record{
		OrganizationID: org,
		Source:         "task1",
		Meter:          "authorization_token",
		Quantity:       1,
		Occurred:       now,
	}
	if module.Usage.Consume(ctx, r) == nil {
		t.Fatal("charged monthly credits while paused")
	}
	_, err = q.UpdateBillingCreditBalance(ctx, sqlc.UpdateBillingCreditBalanceParams{
		OrganizationID: org, PrepaidMicros: plans.MinimumTopUpMicros, MonthlyMicros: balance.MonthlyMicros, MonthlyExpiresAt: balance.MonthlyExpiresAt,
	})
	must(err)
	must(module.Usage.Consume(ctx, r))
	// Concurrent requests share the same two PAYG slots.
	var calls []uuid.UUID
	for range 4 {
		calls = append(calls, newCall())
	}
	for _, id := range calls {
		go func() {
			results <- pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
				_, err := module.Admission.Reserve(ctx, tx, admission.Request{
					OrganizationID: org,
					CallID:         id,
					Seconds:        60,
				})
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
