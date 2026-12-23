package retention

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
)

func RegisterRoutes(router chi.Router, config huma.Config, h *Handler, auth func(http.Handler) http.Handler) {
	const prefix = "/retention-policies"
	router.Route(prefix, func(r chi.Router) {
		r.Use(auth)
		api := httpapi.Mount(r, config, prefix)
		resource := &huma.Param{
			Name:     "resource",
			In:       "path",
			Required: true,
			Schema: &huma.Schema{
				Type: "string",
				Enum: []any{ResourceRecordings, ResourceConversations, ResourceAuditEvents},
			},
		}

		httpapi.Route{
			ID:                "listRetentionPolicies",
			Tag:               "Retention",
			Method:            http.MethodGet,
			Path:              "/",
			OrganizationToken: true,
			Output:            httpapi.Success[RetentionList]{},
		}.RegisterOrganization(api, h.List)

		httpapi.Route{
			ID:                "setRetentionPolicy",
			Tag:               "Retention",
			Method:            http.MethodPut,
			Path:              "/{resource}",
			OrganizationToken: true,
			Parameters:        []*huma.Param{resource},
			Input:             UpsertRequest{},
			Output:            httpapi.Success[Policy]{},
			Errors:            []int{409, 503},
		}.RegisterOrganization(api, h.Upsert)

		httpapi.Route{
			ID:                "deleteRetentionPolicy",
			Tag:               "Retention",
			Method:            http.MethodDelete,
			Path:              "/{resource}",
			OrganizationToken: true,
			Parameters:        []*huma.Param{resource},
			Errors:            []int{409, 503},
		}.RegisterOrganization(api, h.Delete)
	})
}
