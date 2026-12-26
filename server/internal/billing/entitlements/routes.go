package entitlements

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/billing/accounts"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
)

func RegisterRoutes(router chi.Router, s *Service, auth func(http.Handler) http.Handler) {
	api := httpapi.Mount(router.With(auth), "")
	accounts.Register(api, httpapi.Route{
		ID:     "getEntitlements",
		Method: http.MethodGet,
		Path:   "/billing/entitlements",
		Output: httpapi.Success[plans.Entitlements]{},
	}, s.Get)
}
