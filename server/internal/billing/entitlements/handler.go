package entitlements

import (
	"errors"
	"net/http"
	"time"

	"github.com/kegryn/kegryn/server/internal/billing/accounts"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/pkg/httputil"
)

// ServeHTTP reports eligibility. Provisioning and user permissions remain separate.
func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	org, err := accounts.OrganizationID(r)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	plan, err := s.Resolve(r.Context(), org, time.Now())
	if errors.Is(err, ErrDenied) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	httputil.OK(w, View(plan))
}

func View(plan plans.Plan) map[string]any {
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
