package plans

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/billing/accounts"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
)

func RegisterRoutes(router chi.Router, auth func(http.Handler) http.Handler) {
	api := httpapi.Mount(router.With(auth), "")
	accounts.Register(api, httpapi.Route{
		ID:     "listBillingPlans",
		Method: http.MethodGet,
		Path:   "/billing/plans",
		Output: httpapi.Success[PlanCatalog]{},
	}, List)
}
