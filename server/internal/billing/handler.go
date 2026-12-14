package billing

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/pkg/httputil"
)

func listPlans(w http.ResponseWriter, _ *http.Request, _ uuid.UUID) {
	items := make([]map[string]any, 0, 4)
	for _, code := range []plans.Code{plans.Developer, plans.Starter, plans.Growth} {
		p, err := plans.Lookup(code)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		item := entitlements.View(p)
		item["monthly_price_micros"] = p.MonthlyPriceMicros
		item["monthly_credit_micros"] = p.MonthlyCreditMicros
		item["minimum_top_up_micros"] = plans.MinimumTopUpMicros
		items = append(items, item)
	}
	items = append(items, map[string]any{"plan": plans.Enterprise, "custom_terms": true, "minimum_concurrent_calls": 250})
	httputil.OK(w, map[string]any{"currency": "USD", "plans": items})
}

func (m *Module) currentSubscription(ctx context.Context, org uuid.UUID) (map[string]any, error) {
	row, err := m.queries.GetCurrentBillingSubscription(ctx, sqlc.GetCurrentBillingSubscriptionParams{OrganizationID: org})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"plan":                row.PlanCode,
		"status":              row.Status,
		"period_start":        row.PeriodStart,
		"period_end":          row.PeriodEnd,
		"scheduled_action":    row.ScheduledAction,
		"scheduled_at":        row.ScheduledAt,
		"failed_period_start": row.FailedPeriodStart,
	}, nil
}

func (m *Module) subscription(w http.ResponseWriter, r *http.Request, org uuid.UUID) {
	sub, err := m.currentSubscription(r.Context(), org)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	httputil.OK(w, map[string]any{"subscription": sub})
}

func (m *Module) overview(w http.ResponseWriter, r *http.Request, org uuid.UUID) {
	ctx := r.Context()
	view, ok := m.Entitlements.CurrentView(w, r, org)
	if !ok {
		return
	}
	sub, err := m.currentSubscription(ctx, org)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	wallet, err := m.Automation.Read(ctx, org)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	httputil.OK(w, map[string]any{
		"organization_id": org,
		"currency":        "USD",
		"entitlements":    view,
		"wallet":          wallet,
		"subscription":    sub,
	})
}

// Both history queries use the same tenant, date bounds and pagination.
func history[P sqlc.ListBillingUsageParams | sqlc.ListBillingLedgerParams, T any](
	key string, list func(context.Context, P) ([]T, error),
) func(http.ResponseWriter, *http.Request, uuid.UUID) {
	return func(w http.ResponseWriter, r *http.Request, org uuid.UUID) {
		page, err := historyPage(r, org)
		if err != nil {
			httputil.Error(w, err)
			return
		}
		rows, err := list(r.Context(), P(page))
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		limit := int(page.PageSize) - 1
		httputil.OK(w, map[string]any{
			key:        rows[:min(len(rows), limit)],
			"limit":    limit,
			"offset":   page.PageOffset,
			"has_more": len(rows) > limit,
		})
	}
}
