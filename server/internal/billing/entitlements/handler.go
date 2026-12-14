package entitlements

import (
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/pkg/httputil"
)

// Get reports eligibility. Provisioning and user permissions remain separate.
func (s *Service) Get(w http.ResponseWriter, r *http.Request, org uuid.UUID) {
	view, ok := s.CurrentView(w, r, org)
	if ok {
		httputil.OK(w, view)
	}
}

// CurrentView writes the HTTP error if the effective plan is unavailable.
func (s *Service) CurrentView(w http.ResponseWriter, r *http.Request, org uuid.UUID) (map[string]any, bool) {
	plan, err := s.Resolve(r.Context(), org, time.Now())
	if errors.Is(err, ErrDenied) {
		w.WriteHeader(http.StatusForbidden)
		return nil, false
	}
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return nil, false
	}
	return View(plan), true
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
