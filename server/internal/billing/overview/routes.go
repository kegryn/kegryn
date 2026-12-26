package overview

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/billing/accounts"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
)

func RegisterRoutes(router chi.Router, h Handler, auth func(http.Handler) http.Handler) {
	api := httpapi.Mount(router.With(auth), "")
	accounts.Register(api, httpapi.Route{
		ID:     "getBillingOverview",
		Method: http.MethodGet,
		Path:   "/billing",
		Output: httpapi.Success[BillingOverview]{},
	}, h.Get)
	// Preserve the existing trailing-slash alias without duplicating the operation.
	api.Handle(http.MethodGet, "/billing/", accounts.WithOrganization(h.Get))
}
