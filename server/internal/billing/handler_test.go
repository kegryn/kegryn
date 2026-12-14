package billing_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/kegryn/kegryn/server/internal/billing"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/platform/middleware"
	"github.com/kegryn/kegryn/server/internal/security/authn"
)

func TestBillingAPI(t *testing.T) {
	ctx := t.Context()
	db, other, cat, must := billingFixture(t)
	q := sqlc.New(db)
	id := uuid.NewString()
	user, err := q.ResolveBFFIdentityUser(ctx, sqlc.ResolveBFFIdentityUserParams{
		IdentityIssuer:  "test",
		IdentitySubject: id,
		Email:           id + "@example.org",
	})
	must(err)
	org, err := q.CreateOrganizationWithOwner(ctx, sqlc.CreateOrganizationWithOwnerParams{Name: "api", UserID: user.ID})
	must(err)
	client, _ := testPaddle(t, cat.TopUp.PriceID)
	m := billing.New(db, client, cat)
	router := chi.NewRouter()
	memberships := middleware.NewOrganizationMiddleware(q)
	router.Route("/v1", func(api chi.Router) {
		billing.RegisterRoutes(router, api, m, func(resource string) func(http.Handler) http.Handler {
			if resource != "billing" {
				t.Fatal(resource)
			}
			return func(next http.Handler) http.Handler {
				return memberships.Require(memberships.RequireAccess(resource)(next))
			}
		})
	})
	principal := authn.Principal{
		Subject:    authn.Subject{ID: user.ID, Type: authn.SubjectUser},
		Credential: authn.Credential{Type: authn.CredentialBFFAssertion},
	}
	request := func(method, path, body, tenant string, status int) string {
		t.Helper()
		r := httptest.NewRequest(method, "/v1/billing"+path, strings.NewReader(body))
		if status != 401 {
			r = r.WithContext(authn.WithPrincipal(r.Context(), principal))
		}
		r.Header.Set("X-Organization-ID", tenant)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s got %d want %d %s", method, path, w.Code, status, w.Body)
		}
		if status == 200 && w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("cacheable billing data")
		}
		return w.Body.String()
	}
	tenant := org.ID.String()
	request("GET", "", "", tenant, 401)
	request("GET", "/wallet", "", "", 400)
	request("GET", "/usage", "", other.String(), 404)
	for _, path := range []string{"", "/plans", "/wallet", "/entitlements", "/subscription", "/usage", "/ledger"} {
		body := request("GET", path, "", tenant, 200)
		if path == "" && !strings.Contains(body, `"subscription":null`) {
			t.Fatal(body)
		}
		if path == "/plans" && !strings.Contains(body, `"monthly_credit_micros":220000000`) {
			t.Fatal(body)
		}
	}
	request("POST", "/checkout", `{"plan":"enterprise"}`, tenant, 400)
	request("POST", "/portal", "", tenant, 409)
	request("POST", "/subscription/change", `{"action":"cancel","plan":"starter"}`, tenant, 400)
	request("POST", "/subscription/change", `{"plan":"starter"}`, tenant, 409)
	request("POST", "/subscription/cancel", "", tenant, 409)
	request("PUT", "/auto-recharge", `{"usage_limit_micros":12345}`, tenant, 204)
	request("PUT", "/auto-recharge", `{"auto_recharge":false}`, tenant, 204)
	if body := request("GET", "/wallet", "", tenant, 200); !strings.Contains(body, `"usage_limit_micros":12345`) {
		t.Fatal(body)
	}
	request("POST", "/top-up", `{"request_id":"`+uuid.NewString()+`","amount_usd":10}`, tenant, 201)
	_, err = q.EnsureBillingAccount(ctx, sqlc.EnsureBillingAccountParams{OrganizationID: other})
	must(err)
	for i, owner := range []uuid.UUID{org.ID, org.ID, other} {
		amount := int64(i+1) * 500
		_, err = q.CreateBillingUsageRecord(ctx, sqlc.CreateBillingUsageRecordParams{
			OrganizationID:  owner,
			Meter:           "runtime_second",
			Quantity:        int64(i + 1),
			UnitPriceMicros: 500,
			AmountMicros:    amount,
			SourceKey:       uuid.NewString(),
			OccurredAt: pgtype.Timestamptz{
				Time:  time.Date(2026, 1, i+1, 0, 0, 0, 0, time.UTC),
				Valid: true,
			},
		})
		must(err)
		_, err = q.AppendBillingLedgerEntry(ctx, sqlc.AppendBillingLedgerEntryParams{
			OrganizationID: owner,
			Kind:           "usage",
			AmountMicros:   -amount,
			Bucket:         "prepaid",
			IdempotencyKey: uuid.NewString(),
		})
		must(err)
	}
	for _, path := range []string{"/usage", "/ledger"} {
		body := request("GET", path+"?limit=1", "", tenant, 200)
		if !strings.Contains(body, `"has_more":true`) {
			t.Fatal(body)
		}
		for _, unexpected := range []string{`"amount_micros":1500`, `"amount_micros":-1500`, "source_key", "idempotency_key"} {
			if strings.Contains(body, unexpected) {
				t.Fatalf("%s leaked %s", path, unexpected)
			}
		}
		body = request("GET", path+"?limit=1&offset=1", "", tenant, 200)
		if !strings.Contains(body, `"has_more":false`) {
			t.Fatal(body)
		}
		for _, query := range []string{"?limit=101", "?offset=-1", "?from=bad", "?from=2026-01-02T00:00:00Z&to=2026-01-01T00:00:00Z"} {
			request("GET", path+query, "", tenant, 400)
		}
	}
	body := request("GET", "/usage?from=2026-01-01T00:00:00Z&to=2026-01-02T00:00:00Z", "", tenant, 200)
	if !strings.Contains(body, `"quantity":1`) || strings.Contains(body, `"quantity":2`) {
		t.Fatal(body)
	}
}
