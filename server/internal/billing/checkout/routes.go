package checkout

import (
	"net/http"

	"github.com/kegryn/kegryn/server/internal/billing/accounts"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
)

func RegisterRoutes(api httpapi.MountedAPI, h *Handler) {
	accounts.Register(api, httpapi.Route{
		ID:     "createCheckout",
		Method: http.MethodPost,
		Path:   "/billing/checkout",
		Input:  CheckoutRequest{},
		Output: httpapi.Success[accounts.BillingLink]{},
		Status: http.StatusCreated,
		Errors: []int{409, 502},
	}, h.Checkout)
	accounts.Register(api, httpapi.Route{
		ID:     "createTopUp",
		Method: http.MethodPost,
		Path:   "/billing/top-up",
		Input:  TopUpRequest{},
		Output: httpapi.Success[accounts.BillingLink]{},
		Status: http.StatusCreated,
		Errors: []int{409, 502},
	}, h.TopUp)
}
