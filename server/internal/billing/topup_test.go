package billing_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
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
	"github.com/kegryn/kegryn/server/internal/billing"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/billing/subscriptions"
	"github.com/kegryn/kegryn/server/internal/billing/webhooks"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/database/testdb"
	"github.com/kegryn/kegryn/server/internal/integrations/paddle"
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
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || len(payload.Items) != 1 || payload.Items[0].Quantity != 10 || payload.Items[0].PriceID != price {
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

func TestSignedPrepaidCheckout(t *testing.T) {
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
	a, b := strings.Repeat("a", 26), strings.Repeat("b", 26)
	cat, err := plans.NewCatalog(plans.CatalogConfig{
		TopUpProductID:   "pro_" + strings.Repeat("c", 26),
		TopUpPriceID:     "pri_" + strings.Repeat("c", 26),
		StarterProductID: "pro_" + a,
		StarterPriceID:   "pri_" + a,
		GrowthProductID:  "pro_" + b,
		GrowthPriceID:    "pri_" + b,
	})
	must(err)
	client, created := testPaddle(t, cat.TopUp.PriceID)
	module := billing.New(db, client, cat)
	router := chi.NewRouter()
	router.Route("/v1", func(api chi.Router) {
		billing.RegisterRoutes(router, api, module, func(resource string) func(http.Handler) http.Handler {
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
	id := uuid.NewString()
	for _, want := range []int{401, 400, 201, 201} {
		amount := 10
		if want == 400 {
			amount = 9
		}
		req := httptest.NewRequest("POST", "/v1/organizations/"+org.String()+"/billing/top-up", strings.NewReader(fmt.Sprintf(`{"amount_usd":%d,"request_id":"%s"}`, amount, id)))
		req.Header.Set("Content-Type", "application/json")
		if want != 401 {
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
	item := subscriptions.Item{Quantity: 10}
	item.Price.ID = cat.TopUp.PriceID
	item.Price.Product = cat.TopUp.ProductID
	e := webhooks.Event{ID: "evt_1", Type: "transaction.completed", Data: subscriptions.Data{ID: "txn_1", Customer: "ctm_1", Status: "completed", Currency: "USD", Items: []subscriptions.Item{item}}}
	totals := &e.Data.Details.Totals
	totals.Total, totals.Subtotal, totals.Discount, totals.Credit = "999", "1000", "0", "0"
	if deliver(e) == nil {
		t.Fatal("accepted underpayment")
	}
	totals.Total = "1000"
	body, err := json.Marshal(e)
	must(err)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("POST", "/v1/webhooks/paddle", strings.NewReader(string(body))))
	if w.Code != 401 {
		t.Fatal("accepted unsigned transaction")
	}
	must(deliver(e))
	must(deliver(e))
	e.ID = "evt_2"
	must(deliver(e))
	balance, err := q.GetBillingCreditBalance(ctx, sqlc.GetBillingCreditBalanceParams{OrganizationID: org})
	must(err)
	if balance.PrepaidMicros != 10_000_000 {
		t.Fatal(balance)
	}
}
