package overview

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/kegryn/kegryn/server/internal/billing/accounts"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
)

func RegisterRoutes(api httpapi.MountedAPI, h Handler) {
	accounts.Register(api, httpapi.Route{
		ID:     "getBillingOverview",
		Method: http.MethodGet,
		Path:   "/billing",
		Output: httpapi.Success[BillingOverview]{},
	}, h.Get)
	// Preserve the existing trailing-slash alias without duplicating the operation.
	api.Adapter().Handle(&huma.Operation{Method: http.MethodGet, Path: "/billing/"}, func(ctx huma.Context) {
		req, w := humachi.Unwrap(ctx)
		accounts.WithOrganization(h.Get)(w, req)
	})
}
