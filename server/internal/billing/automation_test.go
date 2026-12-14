package billing_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	sdk "github.com/PaddleHQ/paddle-go-sdk/v6"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/kegryn/kegryn/server/internal/billing"
	"github.com/kegryn/kegryn/server/internal/billing/automation"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/billing/subscriptions"
	"github.com/kegryn/kegryn/server/internal/billing/webhooks"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/integrations/paddle"
)

func TestRecharge(t *testing.T) {
	for _, scenario := range []string{"completed", "failed", "uncertain", "mismatch", "payment_mismatch"} {
		t.Run(scenario, func(t *testing.T) {
			ctx := context.Background()
			db, org, cat, must := billingFixture(t)
			q := sqlc.New(db)
			var charges atomic.Int32
			var attempt atomic.Value
			payment := func() subscriptions.Data {
				item := subscriptions.Item{Quantity: 1}
				item.Price.CustomData.RechargeID = attempt.Load().(string)
				item.Price.Product = cat.TopUp.ProductID
				item.Price.ID = "pri_custom"
				d := subscriptions.Data{
					ID:           "txn_recharge",
					Status:       "completed",
					Origin:       "subscription_charge",
					Customer:     "ctm_one",
					Subscription: "sub_one",
					Items:        []subscriptions.Item{item},
					Currency:     "USD",
				}
				totals := &d.Details.Totals
				totals.Total, totals.Subtotal, totals.Discount, totals.Credit = "1000", "1000", "0", "0"
				return d
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.Method + " " + r.URL.Path {
				case "POST /subscriptions/sub_one/charge":
					charges.Add(1)
					var req struct {
						Items     []subscriptions.Item `json:"items"`
						Effective string               `json:"effective_from"`
					}
					if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Items) != 1 || req.Effective != "immediately" {
						t.Error("bad charge payload", err)
						w.WriteHeader(400)
						return
					}
					if _, err := uuid.Parse(req.Items[0].Price.CustomData.RechargeID); err != nil {
						t.Error(err)
					}
					attempt.Store(req.Items[0].Price.CustomData.RechargeID)
					if scenario == "uncertain" {
						w.WriteHeader(503)
						fmt.Fprint(w, `{"error":{"code":"internal_error"}}`)
						return
					}
					fmt.Fprint(w, `{"data":{"id":"sub_one","status":"active"}}`)
				case "GET /events":
					event := webhooks.Event{ID: "evt_recovered", Type: "transaction.completed", Data: payment()}
					json.NewEncoder(w).Encode(map[string]any{"data": []webhooks.Event{event}})
				case "GET /transactions/txn_recharge":
					verified := payment()
					if scenario == "payment_mismatch" {
						verified.Details.Totals.Total = "999"
					}
					json.NewEncoder(w).Encode(map[string]any{"data": verified})
				default:
					t.Errorf("unexpected %s", r.URL)
					w.WriteHeader(404)
				}
			}))
			defer server.Close()
			api, err := sdk.New("test", sdk.WithBaseURL(server.URL), sdk.WithClient(server.Client()))
			must(err)
			client := &paddle.Client{SDK: api}
			m := billing.New(db, client, cat)
			settings := automation.Settings{AutoRecharge: true, Amount: 10_000_000, Threshold: 2_000_000, RechargeLimit: 10_000_000}
			if err = m.Automation.Configure(ctx, org, settings); !errors.Is(err, automation.ErrSubscription) {
				t.Fatal("PAYG autocharge", err)
			}
			_, err = q.EnsureBillingAccount(ctx, sqlc.EnsureBillingAccountParams{OrganizationID: org})
			must(err)
			_, err = q.BindBillingPaddleCustomer(ctx, sqlc.BindBillingPaddleCustomerParams{OrganizationID: org, PaddleCustomerID: "ctm_one"})
			must(err)
			_, err = q.CreateBillingCreditBalance(ctx, sqlc.CreateBillingCreditBalanceParams{OrganizationID: org})
			must(err)
			stamp := func(offset time.Duration) pgtype.Timestamptz {
				return pgtype.Timestamptz{Time: time.Now().UTC().Add(offset), Valid: true}
			}
			price, err := cat.Mapping(plans.Starter)
			must(err)
			end := stamp(time.Hour)
			_, err = q.UpsertBillingSubscription(ctx, sqlc.UpsertBillingSubscriptionParams{
				OrganizationID: org, PaddleSubscriptionID: "sub_one", PaddleProductID: price.ProductID, PaddlePriceID: price.PriceID, PlanCode: "starter", Status: "active",
				ProviderUpdatedAt: stamp(0), PeriodStart: stamp(-time.Hour), PeriodEnd: end,
			})
			must(err)
			must(q.GrantBillingCredits(ctx, sqlc.GrantBillingCreditsParams{
				OrganizationID: org,
				Amount:         1_000_000,
				PeriodEnd:      end,
				SubscriptionID: "sub_one",
				PriceID:        price.PriceID,
			}))
			if scenario != "mismatch" {
				_, err = q.AppendBillingLedgerEntry(ctx, sqlc.AppendBillingLedgerEntryParams{
					OrganizationID: org,
					Bucket:         "monthly",
					AmountMicros:   1_000_000,
					Kind:           "grant",
					IdempotencyKey: "seed",
				})
				must(err)
			}
			must(m.Automation.Configure(ctx, org, settings))
			results := make(chan error, 2)
			for range 2 {
				go func() { results <- m.Automation.Run(ctx) }()
			}
			runErr := errors.Join(<-results, <-results)
			if scenario != "uncertain" {
				must(runErr)
			}
			read := func() automation.Snapshot { v, e := m.Automation.Read(ctx, org); must(e); return v }
			if scenario == "mismatch" {
				if charges.Load() != 0 || !read().Mismatch {
					t.Fatal("drift did not suspend recharge")
				}
				return
			}
			if charges.Load() != 1 || read().Prepaid != 0 {
				t.Fatal("unexpected charge count or early funding", charges.Load(), read())
			}
			switch scenario {
			case "payment_mismatch":
				must(m.Recovery.Recover(ctx, client))
				if !read().Blocked {
					t.Fatal("provider mismatch did not suspend spending")
				}
			case "completed":
				must(m.Recovery.Recover(ctx, client))
				if read().Prepaid != 10_000_000 || read().Blocked {
					t.Fatal("Paddle event replay did not recover missing payment", read())
				}
				must(m.Recovery.Process(ctx, webhooks.Event{ID: "evt_duplicate", Type: "transaction.completed", Data: payment()}))
				if v := read(); v.Prepaid != 10_000_000 || v.RechargeStatus != "completed" {
					t.Fatal(v)
				}
				must(q.DebitBillingCredits(ctx, sqlc.DebitBillingCreditsParams{OrganizationID: org, Prepaid: 10_000_000}))
				_, err = q.AppendBillingLedgerEntry(ctx, sqlc.AppendBillingLedgerEntryParams{
					OrganizationID: org,
					Bucket:         "prepaid",
					AmountMicros:   -10_000_000,
					Kind:           "usage",
					IdempotencyKey: "spend",
				})
				must(err)
				must(m.Automation.Configure(ctx, org, settings))
			case "failed":
				d := payment()
				d.Status = "past_due"
				must(m.Recovery.Process(ctx, webhooks.Event{ID: "evt_failure", Type: "transaction.payment_failed", Data: d}))
				if v := read(); v.AutoRecharge || v.RechargeStatus != "failed" {
					t.Fatal(v)
				}
			case "uncertain":
				if v := read(); runErr == nil || v.AutoRecharge || v.RechargeStatus != "uncertain" {
					t.Fatal(v, runErr)
				}
				must(m.Automation.Configure(ctx, org, settings))
			}
			must(m.Automation.Run(ctx))
			if charges.Load() != 1 {
				t.Fatal("duplicate recharge")
			}
			worker := "test"
			rows, err := q.ClaimPendingEvents(ctx, sqlc.ClaimPendingEventsParams{LockedBy: &worker, BatchSize: 20})
			must(err)
			var low int
			var alert bool
			for _, r := range rows {
				if r.Subject == "billing.wallet.recharge_"+scenario || r.Subject == "billing.wallet.payment_mismatch" && scenario == "payment_mismatch" {
					alert = true
				}
				if r.Subject == "billing.wallet.low_balance" {
					low++
				}
			}
			if scenario != "completed" && !alert {
				t.Fatal("missing wallet alert", scenario)
			}
			if low != 1 {
				t.Fatal("low balance notifications", low)
			}
		})
	}
}

func TestRecoverPendingTopUp(t *testing.T) {
	ctx := context.Background()
	db, org, cat, must := billingFixture(t)
	q := sqlc.New(db)
	_, err := q.EnsureBillingAccount(ctx, sqlc.EnsureBillingAccountParams{OrganizationID: org})
	must(err)
	_, err = q.CreateBillingCreditBalance(ctx, sqlc.CreateBillingCreditBalanceParams{OrganizationID: org})
	must(err)
	must(q.CreateBillingTopup(ctx, sqlc.CreateBillingTopupParams{
		OrganizationID: org,
		TransactionID:  "txn_lost",
		RequestID:      uuid.New(),
		AmountMicros:   10_000_000,
		ProductID:      cat.TopUp.ProductID,
		PriceID:        cat.TopUp.PriceID,
	}))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/events" {
			fmt.Fprint(w, `{"data":[]}`)
			return
		}
		fmt.Fprintf(w, `{"data":{"id":"txn_lost","customer_id":"ctm_one","status":"completed","currency_code":"USD","items":[{"quantity":10,"price":{"id":%q,"product_id":%q}}],"details":{"totals":{"subtotal":"1000","total":"1000","discount":"0","credit":"0"}}}}`, cat.TopUp.PriceID, cat.TopUp.ProductID)
	}))
	defer server.Close()
	api, err := sdk.New("test", sdk.WithBaseURL(server.URL), sdk.WithClient(server.Client()))
	must(err)
	must(webhooks.NewService(db, cat).Recover(ctx, &paddle.Client{SDK: api}))
	b, err := q.GetBillingCreditBalance(ctx, sqlc.GetBillingCreditBalanceParams{OrganizationID: org})
	must(err)
	if b.PrepaidMicros != 10_000_000 {
		t.Fatal(b)
	}
}

func TestWalletSettingsRoutes(t *testing.T) {
	db, org, cat, _ := billingFixture(t)
	m := billing.New(db, &paddle.Client{}, cat)
	router := chi.NewRouter()
	billing.RegisterRoutes(router, router, m, func(resource string) func(http.Handler) http.Handler {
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
	request := func(method, body string, status int) string {
		t.Helper()
		r := httptest.NewRequest(method, "/organizations/"+org.String()+"/billing/wallet", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if status != 401 {
			r.Header.Set("Authorization", "test")
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s returned %d: %s", method, w.Code, w.Body)
		}
		return w.Body.String()
	}
	request("PUT", "{}", 401)
	request("PUT", `{"threshold_micros":-1}`, 400)
	request("PUT", `{"auto_recharge":true,"recharge_micros":9000000,"recharge_limit_micros":10000000}`, 400)
	request("PUT", `{"auto_recharge":true,"recharge_micros":10000000,"recharge_limit_micros":10000000}`, 409)
	request("PUT", `{"threshold_micros":2000000,"usage_limit_micros":15000000}`, 204)
	body := request("GET", "", 200)
	if !strings.Contains(body, `"threshold_micros":2000000`) || !strings.Contains(body, `"usage_limit_micros":15000000`) {
		t.Fatal(body)
	}
}
