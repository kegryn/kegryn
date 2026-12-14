package billing_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	sdk "github.com/PaddleHQ/paddle-go-sdk/v6"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/kegryn/kegryn/server/internal/billing"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/billing/subscriptions"
	"github.com/kegryn/kegryn/server/internal/billing/webhooks"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/integrations/paddle"
)

func TestSubscriptionLifecycle(t *testing.T) {
	ctx := context.Background()
	db, org, cat, must := billingFixture(t)
	q := sqlc.New(db)
	_, err := q.EnsureBillingAccount(ctx, sqlc.EnsureBillingAccountParams{OrganizationID: org})
	must(err)
	_, err = q.CreateBillingCreditBalance(ctx, sqlc.CreateBillingCreditBalanceParams{OrganizationID: org})
	must(err)
	item := func(code plans.Code) subscriptions.Item {
		m, err := cat.Mapping(code)
		must(err)
		i := subscriptions.Item{Quantity: 1}
		i.Price.ID = m.PriceID
		i.Price.Product = m.ProductID
		return i
	}
	starter, growth := item(plans.Starter), item(plans.Growth)
	id, err := q.BeginBillingCheckout(ctx, sqlc.BeginBillingCheckoutParams{OrganizationID: org, PriceID: starter.Price.ID})
	must(err)
	must(q.SetBillingCheckoutTransaction(ctx, sqlc.SetBillingCheckoutTransactionParams{ID: id, TransactionID: "txn_initial"}))
	service := webhooks.NewService(db, cat)
	deliver := func(kind string, d subscriptions.Data) error {
		return service.Process(ctx, webhooks.Event{ID: uuid.NewString(), Type: kind, Data: d})
	}
	access := entitlements.NewService(db)
	check := func(at time.Time, code plans.Code, credits int64) {
		t.Helper()
		plan, err := access.Resolve(ctx, org, at)
		must(err)
		b, err := q.GetBillingCreditBalance(ctx, sqlc.GetBillingCreditBalanceParams{OrganizationID: org})
		must(err)
		if plan.Code != code || b.MonthlyMicros != credits {
			t.Fatalf("got %s %d, want %s %d", plan.Code, b.MonthlyMicros, code, credits)
		}
	}
	now := time.Now().UTC().Truncate(time.Second)
	period := &subscriptions.Period{Start: now.Add(-24 * time.Hour), End: now.Add(24 * time.Hour)}
	sub := subscriptions.Data{ID: "sub_one", Customer: "ctm_one", Transaction: "txn_initial", Current: period, Updated: now, Status: "active", Items: []subscriptions.Item{starter}}
	must(deliver("subscription.created", sub))
	check(now, plans.Developer, 0)
	payment := subscriptions.Data{ID: sub.Transaction, Customer: sub.Customer, Subscription: sub.ID, Status: "completed", Origin: "api", Items: sub.Items, Paid: period, Currency: "USD"}
	payment.Details.Totals.Total = "4900"
	must(deliver("transaction.completed", payment))
	check(now, plans.Starter, 50_000_000)

	// Payment can arrive before the price update. Its event must remain retryable.
	payment.ID = "txn_upgrade"
	payment.Origin = "subscription_update"
	payment.Details.Totals.Total = "7500"
	growth.Proration = &subscriptions.Proration{Rate: "0.5", Period: subscriptions.Period{Start: now, End: period.End}}
	payment.Items = []subscriptions.Item{starter, growth}
	upgrade := webhooks.Event{ID: "evt_upgrade", Type: "transaction.completed", Data: payment}
	if service.Process(ctx, upgrade) == nil {
		t.Fatal("unbound upgrade accepted")
	}
	sync := func(kind, status string, price subscriptions.Item) {
		sub.Updated = sub.Updated.Add(time.Second)
		sub.Status = status
		sub.Items = []subscriptions.Item{price}
		must(deliver(kind, sub))
	}
	sync("subscription.updated", "active", growth)
	check(now, plans.Starter, 50_000_000)
	must(service.Process(ctx, upgrade))
	must(deliver("transaction.completed", payment))
	check(now, plans.Growth, 135_000_000)
	dispute := subscriptions.Data{ID: "adj_upgrade", Transaction: "txn_upgrade", Action: "chargeback", Status: "approved", Customer: sub.Customer, Updated: now, Currency: "USD"}
	dispute.Totals.Total = "7500"
	must(deliver("adjustment.created", dispute))
	check(now, plans.Starter, 50_000_000)
	dispute.Status = "reversed"
	dispute.Updated = now.Add(time.Second)
	must(deliver("adjustment.updated", dispute))
	check(now, plans.Growth, 135_000_000)
	sync("subscription.updated", "active", starter)
	check(now, plans.Starter, 135_000_000)

	next := &subscriptions.Period{Start: period.End, End: period.End.Add(30 * 24 * time.Hour)}
	failure := subscriptions.Data{ID: "txn_next", Origin: "subscription_recurring", Customer: sub.Customer, Subscription: sub.ID, Paid: next}
	must(deliver("transaction.payment_failed", failure))
	check(next.Start.Add(time.Hour), plans.Starter, 135_000_000)
	sync("subscription.past_due", "past_due", starter)
	check(next.Start.Add(24*time.Hour-time.Nanosecond), plans.Starter, 135_000_000)
	check(next.Start.Add(24*time.Hour), plans.Developer, 135_000_000)
	sub.Scheduled = &subscriptions.ScheduledChange{Action: "pause", At: period.End}
	sync("subscription.updated", "active", starter)
	check(period.End, plans.Developer, 135_000_000)
	sub.Scheduled = nil
	sync("subscription.paused", "paused", starter)
	check(now, plans.Developer, 135_000_000)
	sub.Current = &subscriptions.Period{Start: now, End: now.Add(30 * 24 * time.Hour)}
	sync("subscription.resumed", "active", starter)
	check(now, plans.Developer, 135_000_000)
	payment.ID = "txn_resume"
	payment.Origin = "subscription_recurring"
	payment.Paid = sub.Current
	payment.Items = sub.Items
	payment.Details.Totals.Total = "4900"
	must(deliver("transaction.completed", payment))
	check(now, plans.Starter, 50_000_000)
	// A late refund cannot consume the replacement period.
	adj := subscriptions.Data{ID: "adj_old", Action: "refund", Transaction: "txn_initial", Updated: now, Customer: sub.Customer, Currency: "USD", Status: "approved"}
	adj.Totals.Total = "4900"
	must(deliver("adjustment.created", adj))
	check(now, plans.Starter, 50_000_000)
	sub.Scheduled = &subscriptions.ScheduledChange{Action: "cancel", At: sub.Current.End}
	sync("subscription.updated", "active", starter)
	check(now, plans.Starter, 50_000_000)
	check(sub.Current.End, plans.Developer, 50_000_000)
	stale := sub
	sub.Current = nil
	sub.Scheduled = nil
	sync("subscription.canceled", "canceled", starter)
	must(deliver("subscription.updated", stale))
	check(now, plans.Developer, 50_000_000)
}

func TestManagementRoutes(t *testing.T) {
	db, org, cat, must := billingFixture(t)
	ctx := context.Background()
	q := sqlc.New(db)
	_, err := q.EnsureBillingAccount(ctx, sqlc.EnsureBillingAccountParams{OrganizationID: org})
	must(err)
	_, err = q.BindBillingPaddleCustomer(ctx, sqlc.BindBillingPaddleCustomerParams{OrganizationID: org, PaddleCustomerID: "ctm_test"})
	must(err)
	type request struct{ method, path, body string }
	got := make(chan request, 10)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var data json.RawMessage
		_ = json.NewDecoder(r.Body).Decode(&data)
		got <- request{r.Method, r.URL.Path, string(data)}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data":{"id":"sub_test","customer_id":"ctm_test","urls":{"general":{"overview":"https://portal.example/session"}}}}`)
	}))
	defer server.Close()
	client, err := sdk.New("test", sdk.WithBaseURL(server.URL), sdk.WithClient(server.Client()))
	must(err)
	m := billing.New(db, &paddle.Client{SDK: client}, cat)
	router := chi.NewRouter()
	billing.RegisterRoutes(router, router, m, func(resource string) func(http.Handler) http.Handler {
		if resource != "billing" {
			t.Fatal(resource)
		}
		return func(h http.Handler) http.Handler { return h }
	})
	send := func(route, body string, status int) request {
		t.Helper()
		r := httptest.NewRequest("POST", "/organizations/"+org.String()+"/billing/"+route, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %d %s", route, w.Code, w.Body)
		}
		if route == "portal" && (w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(w.Body.String(), "https://portal.example/session")) {
			t.Fatal("portal link")
		}
		select {
		case result := <-got:
			return result
		default:
			t.Fatal("no request")
			return request{}
		}
	}
	if req := send("portal", "", 200); req.path != "/customers/ctm_test/portal-sessions" {
		t.Fatal(req)
	}
	now := time.Now()
	for i, tc := range []struct {
		plan                         plans.Code
		status, body, path, contains string
	}{
		{plans.Starter, "active", `{"action":"change_plan","plan":"growth"}`, "", "prorated_immediately"},
		{plans.Growth, "active", `{"action":"change_plan","plan":"starter"}`, "", "do_not_bill"},
		{plans.Starter, "active", `{"action":"cancel"}`, "/cancel", "next_billing_period"},
		{plans.Starter, "active", `{"action":"pause"}`, "/pause", "next_billing_period"},
		{plans.Starter, "paused", `{"action":"resume"}`, "/resume", "immediately"},
	} {
		mapping, err := cat.Mapping(tc.plan)
		must(err)
		_, err = q.UpsertBillingSubscription(ctx, sqlc.UpsertBillingSubscriptionParams{
			OrganizationID: org, PaddleSubscriptionID: "sub_test", PaddleProductID: mapping.ProductID, PaddlePriceID: mapping.PriceID,
			PlanCode: string(tc.plan), Status: tc.status, ProviderUpdatedAt: pgtype.Timestamptz{Time: now.Add(time.Duration(i) * time.Second), Valid: true},
		})
		must(err)
		req := send("subscription", tc.body, 202)
		if req.path != "/subscriptions/sub_test"+tc.path || !strings.Contains(req.body, tc.contains) || tc.path == "" && req.method != "PATCH" {
			t.Fatal(req)
		}
	}
}
