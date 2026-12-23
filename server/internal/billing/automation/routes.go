package automation

import (
	"net/http"

	"github.com/kegryn/kegryn/server/internal/billing/accounts"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
)

func RegisterRoutes(api httpapi.MountedAPI, s *Service) {
	accounts.Register(api, httpapi.Route{
		ID:     "getBillingLimits",
		Method: http.MethodGet,
		Path:   "/billing/limits",
		Output: httpapi.Success[Limits]{},
	}, s.GetLimits)
	accounts.Register(api, httpapi.Route{
		ID:     "updateBillingLimits",
		Method: http.MethodPatch,
		Path:   "/billing/limits",
		Input:  LimitsPatch{},
	}, s.PatchLimits)
	accounts.Register(api, httpapi.Route{
		ID:     "getAutoRecharge",
		Method: http.MethodGet,
		Path:   "/billing/auto-recharge",
		Output: httpapi.Success[RechargeSettings]{},
	}, s.GetRecharge)
	accounts.Register(api, httpapi.Route{
		ID:     "setAutoRecharge",
		Method: http.MethodPut,
		Path:   "/billing/auto-recharge",
		Input:  RechargeSettings{},
		Errors: []int{409},
	}, s.Update)
}
