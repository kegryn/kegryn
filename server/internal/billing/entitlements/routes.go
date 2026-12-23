package entitlements

import (
	"net/http"

	"github.com/kegryn/kegryn/server/internal/billing/accounts"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
)

func RegisterRoutes(api httpapi.MountedAPI, s *Service) {
	accounts.Register(api, httpapi.Route{
		ID:     "getEntitlements",
		Method: http.MethodGet,
		Path:   "/billing/entitlements",
		Output: httpapi.Success[plans.Entitlements]{},
	}, s.Get)
}
