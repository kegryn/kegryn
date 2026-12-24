package plans

import (
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/pkg/httputil"
)

func List(w http.ResponseWriter, _ *http.Request, _ uuid.UUID) {
	items := make([]PlanOffer, 0, 4)
	for _, code := range []Code{Sandbox, Core, Shield} {
		p, err := Lookup(code)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		view := View(p)
		item := PlanOffer{
			Plan:                     code,
			Features:                 view.Features,
			ConcurrentCalls:          view.ConcurrentCalls,
			Seats:                    view.Seats,
			MaxLogRetentionDays:      view.MaxLogRetentionDays,
			RuntimeSecondMicros:      view.RuntimeSecondMicros,
			AuthorizationTokenMicros: view.AuthorizationTokenMicros,
			MonthlyPriceMicros:       &p.MonthlyPriceMicros,
			MonthlyCreditMicros:      &p.MonthlyCreditMicros,
			MinimumTopUpMicros:       MinimumTopUpMicros,
		}
		if p.MaxExtraLines > 0 {
			item.ExtraLineMonthlyPriceMicros = LinePriceMicros
			item.MaxExtraLines = p.MaxExtraLines
		}
		items = append(items, item)
	}
	items = append(items, PlanOffer{
		Plan:                      Sovereign,
		CustomTerms:               true,
		MinimumConcurrentCalls:    250,
		MinimumMonthlyPriceMicros: MinimumSovereignMonthly,
		Features:                  features(withFeatures(Plan{Code: Sovereign})),
	})
	httputil.OK(w, PlanCatalog{Currency: "USD", Plans: items})
}

func View(plan Plan) Entitlements {
	return Entitlements{
		Plan:                     plan.Code,
		ConcurrentCalls:          plan.ConcurrentCalls,
		Seats:                    plan.Seats,
		MaxLogRetentionDays:      int(plan.LogRetention / (24 * time.Hour)),
		RuntimeSecondMicros:      plan.RuntimeSecondMicros,
		AuthorizationTokenMicros: plan.AuthorizationTokenMicros,
		Features:                 features(plan),
	}
}

func features(plan Plan) PlanFeatures {
	return PlanFeatures{
		MultiTrunkFailover:      plan.MultiTrunkFailover,
		BYOSAudio:               plan.BYOSAudio,
		CustomTokenPolicies:     plan.CustomAuthorizationPolicies,
		DedicatedInfrastructure: plan.DedicatedInfrastructure,
		PrivateNetworking:       plan.PrivateNetworking,
		SSO:                     plan.SSO,
	}
}
