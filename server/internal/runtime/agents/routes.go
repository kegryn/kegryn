package agents

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
	"github.com/kegryn/kegryn/server/pkg/listquery"
)

func RegisterRoutes(router chi.Router, s *Service, auth func(http.Handler) http.Handler) {
	api := httpapi.Mount(router.With(auth), "")
	h := Handler{service: s}
	filters := append(
		httpapi.PageParams("created_at", "name", "status", "updated_at"),
		&huma.Param{Name: "search", In: "query", Schema: &huma.Schema{Type: "string", MaxLength: new(128)}},
		&huma.Param{
			Name:   "status",
			In:     "query",
			Schema: &huma.Schema{Type: "string", Enum: []any{"active", "disabled"}},
		},
	)
	httpapi.Route{
		ID:                "listAgents",
		Method:            http.MethodGet,
		Path:              "/agents",
		Tag:               "Agents",
		OrganizationToken: true,
		Output:            listquery.Result[Agent]{},
		Parameters:        filters,
	}.RegisterOrganization(api, h.list)

	httpapi.Route{
		ID:                "createAgent",
		Method:            http.MethodPost,
		Path:              "/agents",
		Tag:               "Agents",
		OrganizationToken: true,
		Input:             CreateAgent{},
		Output:            httpapi.Success[Agent]{},
		Status:            http.StatusCreated,
		Errors:            []int{409, 503},
	}.RegisterOrganization(api, handle(h.save))

	httpapi.Route{
		ID:                "getAgent",
		Method:            http.MethodGet,
		Path:              "/agents/{id}",
		Tag:               "Agents",
		OrganizationToken: true,
		Output:            httpapi.Success[Agent]{},
		Parameters:        []*huma.Param{httpapi.UUIDPath("id")},
	}.RegisterOrganization(api, handle(h.get))

	httpapi.Route{
		ID:                "updateAgent",
		Method:            http.MethodPatch,
		Path:              "/agents/{id}",
		Tag:               "Agents",
		OrganizationToken: true,
		Input:             SaveRequest{},
		Output:            httpapi.Success[Agent]{},
		Parameters:        []*huma.Param{httpapi.UUIDPath("id")},
		Errors:            []int{409, 503},
	}.RegisterOrganization(api, handle(h.save))

	httpapi.Route{
		ID:                "archiveAgent",
		Method:            http.MethodDelete,
		Path:              "/agents/{id}",
		Tag:               "Agents",
		OrganizationToken: true,
		Parameters:        []*huma.Param{httpapi.UUIDPath("id")},
	}.RegisterOrganization(api, handle(h.archive))
}
