package numbers

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
	"github.com/kegryn/kegryn/server/pkg/listquery"
)

func RegisterRoutes(
	router chi.Router,
	h *Handler,
	auth func(http.Handler) http.Handler,
	idempotency func(http.Handler) http.Handler,
) {
	const prefix = "/numbers"
	router.Route(prefix, func(r chi.Router) {
		r.Use(auth)
		api := httpapi.Mount(r, prefix)
		filters := append(
			httpapi.PageParams("created_at", "number", "status"),
			&huma.Param{
				Name:   "status",
				In:     "query",
				Schema: &huma.Schema{Type: "string", Enum: []any{"active", "disabled", "porting"}},
			},
			&huma.Param{Name: "country_code", In: "query", Schema: &huma.Schema{Type: "string"}},
			&huma.Param{Name: "trunk_id", In: "query", Schema: &huma.Schema{Type: "string", Format: "uuid"}},
			&huma.Param{Name: "voice_enabled", In: "query", Schema: &huma.Schema{Type: "boolean"}},
			&huma.Param{Name: "search", In: "query", Schema: &huma.Schema{Type: "string"}},
		)

		httpapi.Route{
			ID:                "createNumber",
			Method:            http.MethodPost,
			Path:              "/",
			Tag:               "Numbers",
			OrganizationToken: true,
			Input:             CreateNumber{},
			Output:            httpapi.Success[NumberResponse]{},
			Status:            http.StatusCreated,
			Errors:            []int{409, 503},
			Parameters:        []*huma.Param{httpapi.IdempotencyKey()},
		}.RegisterOrganization(api, idempotency(http.HandlerFunc(h.Create)).ServeHTTP)

		httpapi.Route{
			ID:                "listNumbers",
			Method:            http.MethodGet,
			Path:              "/",
			Tag:               "Numbers",
			OrganizationToken: true,
			Output:            listquery.Result[NumberResponse]{},
			Parameters:        filters,
		}.RegisterOrganization(api, h.List)

		httpapi.Route{
			ID:                "getNumber",
			Method:            http.MethodGet,
			Path:              "/{number_id}",
			Tag:               "Numbers",
			OrganizationToken: true,
			Output:            httpapi.Success[NumberResponse]{},
			Parameters:        []*huma.Param{httpapi.UUIDPath("number_id")},
		}.RegisterOrganization(api, h.Get)

		httpapi.Route{
			ID:                "updateNumber",
			Method:            http.MethodPatch,
			Path:              "/{number_id}",
			Tag:               "Numbers",
			OrganizationToken: true,
			Input:             UpdateNumber{},
			Output:            httpapi.Success[NumberResponse]{},
			Errors:            []int{409, 503},
			Parameters:        []*huma.Param{httpapi.UUIDPath("number_id")},
		}.RegisterOrganization(api, h.Update)

		httpapi.Route{
			ID:                "deleteNumber",
			Method:            http.MethodDelete,
			Path:              "/{number_id}",
			Tag:               "Numbers",
			OrganizationToken: true,
			Errors:            []int{409, 503},
			Parameters:        []*huma.Param{httpapi.UUIDPath("number_id")},
		}.RegisterOrganization(api, h.Delete)

		httpapi.Route{
			ID:                "setNumberTrunk",
			Method:            http.MethodPatch,
			Path:              "/{number_id}/trunk",
			Tag:               "Numbers",
			OrganizationToken: true,
			Input:             SetTrunkRequest{},
			Output:            httpapi.Success[NumberResponse]{},
			Errors:            []int{409, 503},
			Parameters:        []*huma.Param{httpapi.UUIDPath("number_id")},
		}.RegisterOrganization(api, h.SetTrunk)

		httpapi.Route{
			ID:                "getNumberAgent",
			Method:            http.MethodGet,
			Path:              "/{number_id}/agent",
			Tag:               "Numbers",
			OrganizationToken: true,
			Output:            httpapi.Success[sqlc.AgentBinding]{},
			Parameters:        []*huma.Param{httpapi.UUIDPath("number_id")},
		}.RegisterOrganization(api, h.GetAgent)

		httpapi.Route{
			ID:                "setNumberAgent",
			Method:            http.MethodPut,
			Path:              "/{number_id}/agent",
			Tag:               "Numbers",
			OrganizationToken: true,
			Input:             SetAgentRequest{},
			Output:            httpapi.Success[sqlc.AgentBinding]{},
			Errors:            []int{409, 503},
			Parameters:        []*huma.Param{httpapi.UUIDPath("number_id")},
		}.RegisterOrganization(api, h.SetAgent)

		httpapi.Route{
			ID:                "removeNumberAgent",
			Method:            http.MethodDelete,
			Path:              "/{number_id}/agent",
			Tag:               "Numbers",
			OrganizationToken: true,
			Errors:            []int{409, 503},
			Parameters:        []*huma.Param{httpapi.UUIDPath("number_id")},
		}.RegisterOrganization(api, h.RemoveAgent)
	})
}
