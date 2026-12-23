package webhooks

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
	"github.com/kegryn/kegryn/server/pkg/listquery"
)

func RegisterRoutes(router chi.Router, config huma.Config, h *Handler, auth func(http.Handler) http.Handler) {
	const prefix = "/webhooks"
	router.Route(prefix, func(r chi.Router) {
		r.Use(auth)
		api := httpapi.Mount(r, config, prefix)

		httpapi.Route{
			ID:                "createWebhook",
			Tag:               "Webhooks",
			Method:            http.MethodPost,
			Path:              "/",
			OrganizationToken: true,
			Input:             CreateWebhook{},
			Output:            httpapi.Success[WebhookSecret]{},
			Status:            http.StatusCreated,
			Errors:            []int{409, 503},
		}.RegisterOrganization(api, h.Create)

		httpapi.Route{
			ID:                "listWebhooks",
			Tag:               "Webhooks",
			Method:            http.MethodGet,
			Path:              "/",
			OrganizationToken: true,
			Parameters: append(httpapi.PageParams("created_at", "url", "updated_at"),
				&huma.Param{Name: "enabled", In: "query", Schema: &huma.Schema{Type: "boolean"}},
				&huma.Param{Name: "search", In: "query", Schema: &huma.Schema{Type: "string"}},
			),
			Output: listquery.Result[WebhookEndpoint]{},
		}.RegisterOrganization(api, h.List)

		httpapi.Route{
			ID:                "getWebhook",
			Tag:               "Webhooks",
			Method:            http.MethodGet,
			Path:              "/{webhook_id}",
			OrganizationToken: true,
			Parameters:        []*huma.Param{httpapi.UUIDPath("webhook_id")},
			Output:            httpapi.Success[WebhookEndpoint]{},
		}.RegisterOrganization(api, h.Get)

		httpapi.Route{
			ID:                "updateWebhook",
			Tag:               "Webhooks",
			Method:            http.MethodPatch,
			Path:              "/{webhook_id}",
			OrganizationToken: true,
			Parameters:        []*huma.Param{httpapi.UUIDPath("webhook_id")},
			Input:             UpdateWebhook{},
			Output:            httpapi.Success[WebhookEndpoint]{},
			Errors:            []int{409, 503},
		}.RegisterOrganization(api, h.Update)

		httpapi.Route{
			ID:                "deleteWebhook",
			Tag:               "Webhooks",
			Method:            http.MethodDelete,
			Path:              "/{webhook_id}",
			OrganizationToken: true,
			Parameters:        []*huma.Param{httpapi.UUIDPath("webhook_id")},
			Errors:            []int{409, 503},
		}.RegisterOrganization(api, h.Delete)

		httpapi.Route{
			ID:                "rotateWebhookSecret",
			Tag:               "Webhooks",
			Method:            http.MethodPost,
			Path:              "/{webhook_id}/rotate-secret",
			OrganizationToken: true,
			Parameters:        []*huma.Param{httpapi.UUIDPath("webhook_id")},
			Output:            httpapi.Success[WebhookSecret]{},
			Errors:            []int{409, 503},
		}.RegisterOrganization(api, h.RotateSecret)

		httpapi.Route{
			ID:                "testWebhook",
			Tag:               "Webhooks",
			Method:            http.MethodPost,
			Path:              "/{webhook_id}/test",
			OrganizationToken: true,
			Parameters:        []*huma.Param{httpapi.UUIDPath("webhook_id")},
			Output:            httpapi.Success[WebhookTest]{},
			Errors:            []int{409, 503},
		}.RegisterOrganization(api, h.Test)

		httpapi.Route{
			ID:                "listWebhookDeliveries",
			Tag:               "Webhooks",
			Method:            http.MethodGet,
			Path:              "/{webhook_id}/deliveries",
			OrganizationToken: true,
			Parameters: append(
				append(
					[]*huma.Param{httpapi.UUIDPath("webhook_id")},
					httpapi.PageParams("created_at", "status", "attempt_count")...),
				&huma.Param{
					Name: "status",
					In:   "query",
					Schema: &huma.Schema{
						Type: "string",
						Enum: []any{"pending", "retrying", "succeeded", "failed", "canceled"},
					},
				},
			),
			Output: listquery.Result[DeliveryResponse]{},
		}.RegisterOrganization(api, h.ListDeliveries)

		httpapi.Route{
			ID:                "getWebhookDelivery",
			Tag:               "Webhooks",
			Method:            http.MethodGet,
			Path:              "/{webhook_id}/deliveries/{delivery_id}",
			OrganizationToken: true,
			Parameters:        []*huma.Param{httpapi.UUIDPath("webhook_id"), httpapi.UUIDPath("delivery_id")},
			Output:            httpapi.Success[DeliveryResponse]{},
		}.RegisterOrganization(api, h.GetDelivery)

		httpapi.Route{
			ID:                "retryWebhookDelivery",
			Tag:               "Webhooks",
			Method:            http.MethodPost,
			Path:              "/{webhook_id}/deliveries/{delivery_id}/retry",
			OrganizationToken: true,
			Parameters:        []*huma.Param{httpapi.UUIDPath("webhook_id"), httpapi.UUIDPath("delivery_id")},
			Output:            httpapi.Success[DeliveryResponse]{},
			Errors:            []int{409, 503},
		}.RegisterOrganization(api, h.Retry)
	})
}
