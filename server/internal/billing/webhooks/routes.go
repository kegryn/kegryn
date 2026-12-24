package webhooks

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
)

const routePath = "/webhooks/paddle"

func RegisterRoutes(router chi.Router, config huma.Config, h *Handler) {
	router.Post(httpapi.VersionPath+routePath, h.ServeHTTP)
	api := httpapi.Mount(router, config, "")
	httpapi.Route{
		ID:                "paddleWebhook",
		Tag:               "Billing",
		Method:            http.MethodPost,
		Path:              routePath,
		Summary:           "Receive signed Paddle billing webhooks",
		Input:             PaddleEvent{},
		Status:            http.StatusOK,
		Errors:            []int{400, 401, 503},
		OmitDefaultErrors: true,
	}.Document(api)
}
