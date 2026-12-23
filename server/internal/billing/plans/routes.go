package plans

import (
	"net/http"

	"github.com/kegryn/kegryn/server/internal/billing/accounts"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
)

func RegisterRoutes(api httpapi.MountedAPI) {
	accounts.Register(api, httpapi.Route{
		ID:     "listBillingPlans",
		Method: http.MethodGet,
		Path:   "/billing/plans",
		Output: httpapi.Success[PlanCatalog]{},
	}, List)
}
