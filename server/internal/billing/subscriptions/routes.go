package subscriptions

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/billing/accounts"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
)

func RegisterRoutes(router chi.Router, h *Handler, auth func(http.Handler) http.Handler) {
	api := httpapi.Mount(router.With(auth), "")
	accounts.Register(api, httpapi.Route{
		ID:     "getSubscription",
		Method: http.MethodGet,
		Path:   "/billing/subscription",
		Output: httpapi.Success[SubscriptionState]{},
	}, h.Get)
	accounts.Register(api, httpapi.Route{
		ID:     "createCustomerPortal",
		Method: http.MethodPost,
		Path:   "/billing/portal",
		Output: httpapi.Success[accounts.BillingLink]{},
		Errors: []int{409, 502},
	}, h.Portal)
	accounts.Register(api, httpapi.Route{
		ID:     "setSubscriptionConcurrency",
		Method: http.MethodPut,
		Path:   "/billing/subscription/concurrency",
		Input:  LineRequest{},
		Status: http.StatusAccepted,
		Errors: []int{409, 502},
	}, h.SetConcurrency)
	accounts.Register(api, httpapi.Route{
		ID:     "changeSubscriptionPlan",
		Method: http.MethodPost,
		Path:   "/billing/subscription/change",
		Input:  ChangeRequest{},
		Status: http.StatusAccepted,
		Errors: []int{409, 502},
	}, h.ChangePlan)
	accounts.Register(api, httpapi.Route{
		ID:     "cancelSubscription",
		Method: http.MethodPost,
		Path:   "/billing/subscription/cancel",
		Status: http.StatusAccepted,
		Errors: []int{409, 502},
	}, h.Cancel)
	accounts.Register(api, httpapi.Route{
		ID:     "pauseSubscription",
		Method: http.MethodPost,
		Path:   "/billing/subscription/pause",
		Status: http.StatusAccepted,
		Errors: []int{409, 502},
	}, h.Pause)
	accounts.Register(api, httpapi.Route{
		ID:     "resumeSubscription",
		Method: http.MethodPost,
		Path:   "/billing/subscription/resume",
		Status: http.StatusAccepted,
		Errors: []int{409, 502},
	}, h.Resume)
}
