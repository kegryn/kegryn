package overview

import (
	"net/http"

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
	api.Handle(http.MethodGet, "/billing/", accounts.WithOrganization(h.Get))
}
