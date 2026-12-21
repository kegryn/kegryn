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
		if code == Growth {
			item["extra_line_monthly_price_micros"] = LinePriceMicros
			item["max_extra_lines"] = MaxExtraLines
		}
		item["monthly_price_micros"] = p.MonthlyPriceMicros
		item["monthly_credit_micros"] = p.MonthlyCreditMicros
		item["minimum_top_up_micros"] = MinimumTopUpMicros
		items = append(items, item)
	}
	items = append(items, map[string]any{
		"plan":                     Enterprise,
		"custom_terms":             true,
		"minimum_concurrent_calls": 250,
		"features":                 features(withFeatures(Plan{Code: Enterprise})),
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
		"features":                   features(plan),
	}
}

func features(plan Plan) map[string]bool {
	return map[string]bool{
		"multi_trunk_failover":     plan.MultiTrunkFailover,
		"pii_redaction":            plan.PIIRedaction,
		"byos_audio":               plan.BYOSAudio,
		"custom_token_policies":    plan.CustomAuthorizationPolicies,
		"dedicated_infrastructure": plan.DedicatedInfrastructure,
		"private_networking":       plan.PrivateNetworking,
		"sso":                      plan.SSO,
	}
}
