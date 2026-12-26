package trunks

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
	"github.com/kegryn/kegryn/server/pkg/listquery"
)

func RegisterRoutes(router chi.Router, h *Handler, auth func(http.Handler) http.Handler) {
	const prefix = "/trunks"
	router.Route(prefix, func(r chi.Router) {
		r.Use(auth)
		api := httpapi.Mount(r, prefix)
		filters := append(
			httpapi.PageParams("created_at", "name", "status"),
			&huma.Param{
				Name:   "status",
				In:     "query",
				Schema: &huma.Schema{Type: "string", Enum: []any{"active", "disabled"}},
			},
			&huma.Param{
				Name:   "direction",
				In:     "query",
				Schema: &huma.Schema{Type: "string", Enum: []any{"inbound", "outbound", "bidirectional"}},
			},
			&huma.Param{Name: "inbound_enabled", In: "query", Schema: &huma.Schema{Type: "boolean"}},
			&huma.Param{Name: "search", In: "query", Schema: &huma.Schema{Type: "string"}},
		)

		httpapi.Route{
			ID:                "createTrunk",
			Method:            http.MethodPost,
			Path:              "/",
			Tag:               "Trunks",
			OrganizationToken: true,
			Input:             CreateTrunk{},
			Output:            httpapi.Success[TrunkResponse]{},
			Status:            http.StatusCreated,
			Errors:            []int{404, 409, 503},
		}.RegisterOrganization(api, h.Create)

		httpapi.Route{
			ID:                "listTrunks",
			Method:            http.MethodGet,
			Path:              "/",
			Tag:               "Trunks",
			OrganizationToken: true,
			Output:            listquery.Result[TrunkResponse]{},
			Parameters:        filters,
		}.RegisterOrganization(api, h.List)

		httpapi.Route{
			ID:                "getTrunk",
			Method:            http.MethodGet,
			Path:              "/{trunk_id}",
			Tag:               "Trunks",
			OrganizationToken: true,
			Output:            httpapi.Success[TrunkResponse]{},
			Parameters:        []*huma.Param{httpapi.UUIDPath("trunk_id")},
		}.RegisterOrganization(api, h.Get)

		httpapi.Route{
			ID:                "updateTrunk",
			Method:            http.MethodPatch,
			Path:              "/{trunk_id}",
			Tag:               "Trunks",
			OrganizationToken: true,
			Input:             UpdateTrunk{},
			Output:            httpapi.Success[TrunkResponse]{},
			Errors:            []int{409, 503},
			Parameters:        []*huma.Param{httpapi.UUIDPath("trunk_id")},
		}.RegisterOrganization(api, h.Update)

		httpapi.Route{
			ID:                "deleteTrunk",
			Method:            http.MethodDelete,
			Path:              "/{trunk_id}",
			Tag:               "Trunks",
			OrganizationToken: true,
			Errors:            []int{409, 503},
			Parameters:        []*huma.Param{httpapi.UUIDPath("trunk_id")},
		}.RegisterOrganization(api, h.Delete)

		httpapi.Route{
			ID:                "validateTrunk",
			Method:            http.MethodPost,
			Path:              "/{trunk_id}/validate",
			Tag:               "Trunks",
			OrganizationToken: true,
			Output:            httpapi.Success[ValidationResponse]{},
			Errors:            []int{409, 503},
			Parameters:        []*huma.Param{httpapi.UUIDPath("trunk_id")},
		}.RegisterOrganization(api, h.Validate)

		httpapi.Route{
			ID:                "setOutboundAuth",
			Method:            http.MethodPut,
			Path:              "/{trunk_id}/outbound-auth",
			Tag:               "Trunks",
			OrganizationToken: true,
			Input:             AuthRequest{},
			Errors:            []int{409, 503},
			Parameters:        []*huma.Param{httpapi.UUIDPath("trunk_id")},
		}.RegisterOrganization(api, h.SetOutboundAuth)

		httpapi.Route{
			ID:                "clearOutboundAuth",
			Method:            http.MethodDelete,
			Path:              "/{trunk_id}/outbound-auth",
			Tag:               "Trunks",
			OrganizationToken: true,
			Errors:            []int{409, 503},
			Parameters:        []*huma.Param{httpapi.UUIDPath("trunk_id")},
		}.RegisterOrganization(api, h.ClearOutboundAuth)

		httpapi.Route{
			ID:                "setInboundAuth",
			Method:            http.MethodPut,
			Path:              "/{trunk_id}/inbound-auth",
			Tag:               "Trunks",
			OrganizationToken: true,
			Input:             InboundAuthRequest{},
			Errors:            []int{409, 503},
			Parameters:        []*huma.Param{httpapi.UUIDPath("trunk_id")},
		}.RegisterOrganization(api, h.SetInboundAuth)

		httpapi.Route{
			ID:                "getInboundAuth",
			Method:            http.MethodGet,
			Path:              "/{trunk_id}/inbound-auth",
			Tag:               "Trunks",
			OrganizationToken: true,
			Output:            httpapi.Success[InboundAuthResponse]{},
			Parameters:        []*huma.Param{httpapi.UUIDPath("trunk_id")},
		}.RegisterOrganization(api, h.GetInboundAuth)
	})
}
