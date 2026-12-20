package plans

import (
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/pkg/httputil"
)

func List(w http.ResponseWriter, _ *http.Request, _ uuid.UUID) {
	items := make([]map[string]any, 0, 4)
	for _, code := range []Code{Developer, Starter, Growth} {
		p, err := Lookup(code)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		item := View(p)
		item["monthly_price_micros"] = p.MonthlyPriceMicros
		item["monthly_credit_micros"] = p.MonthlyCreditMicros
		item["minimum_top_up_micros"] = MinimumTopUpMicros
		items = append(items, item)
	}
	items = append(items, map[string]any{
		"plan":                     Enterprise,
		"custom_terms":             true,
		"minimum_concurrent_calls": 250,
	})
	httputil.OK(w, map[string]any{"currency": "USD", "plans": items})
}

func View(plan Plan) map[string]any {
	return map[string]any{
		"plan":                       plan.Code,
		"concurrent_calls":           plan.ConcurrentCalls,
		"seats":                      plan.Seats,
		"max_log_retention_days":     int(plan.LogRetention / (24 * time.Hour)),
		"runtime_second_micros":      plan.RuntimeSecondMicros,
		"authorization_token_micros": plan.AuthorizationTokenMicros,
		"features": map[string]bool{
			"multi_trunk_failover":     plan.MultiTrunkFailover,
			"byos_audio":               plan.BYOSAudio,
			"customer_managed_kms":     plan.CustomerManagedKMS,
			"custom_token_policies":    plan.CustomAuthorizationPolicies,
			"audit_export":             plan.AdvancedAuditGovernance,
			"trace_export":             plan.TraceExport,
			"dedicated_infrastructure": plan.DedicatedInfrastructure,
			"private_networking":       plan.PrivateNetworking,
			"sso":                      plan.SSO,
		},
	}
}
