package tools

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
)

func RegisterRoutes(router chi.Router, s *Service, auth func(http.Handler) http.Handler) {
	api := httpapi.Mount(router.With(auth), "")
	h := Handler{service: s}
	httpapi.Route{
		ID:                "listAgentTools",
		Method:            http.MethodGet,
		Path:              "/agents/{id}/tools",
		Tag:               "Tools",
		OrganizationToken: true,
		Output:            httpapi.Success[[]Permission]{},
		Parameters:        []*huma.Param{httpapi.UUIDPath("id")},
	}.RegisterOrganization(api, h.permissions)

	httpapi.Route{
		ID:                "setAgentTool",
		Method:            http.MethodPut,
		Path:              "/agents/{id}/tools/{name}",
		Tag:               "Tools",
		OrganizationToken: true,
		Input:             SetPermissionRequest{},
		Parameters: []*huma.Param{
			httpapi.UUIDPath("id"),
			{
				Name:     "name",
				In:       "path",
				Required: true,
				Schema:   &huma.Schema{Type: "string", Enum: []any{CallStatus}},
			},
		},
	}.RegisterOrganization(api, h.permissions)
}
