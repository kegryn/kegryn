package calls

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
	"github.com/kegryn/kegryn/server/pkg/listquery"
)

func RegisterRoutes(
	router chi.Router,
	h *Handler,
	auth func(http.Handler) http.Handler,
	idempotency func(http.Handler) http.Handler,
) {
	const prefix = "/calls"
	router.Route(prefix, func(r chi.Router) {
		r.Use(auth)
		api := httpapi.Mount(r, prefix)
		filters := append(
			httpapi.PageParams("created_at", "started_at", "state"),
			&huma.Param{
				Name: "state",
				In:   "query",
				Schema: &huma.Schema{
					Type: "string",
					Enum: []any{
						"initiating",
						"ringing",
						"answered",
						"active",
						"completed",
						"failed",
						"cancelled",
					},
				},
			},
			&huma.Param{
				Name:   "direction",
				In:     "query",
				Schema: &huma.Schema{Type: "string", Enum: []any{"inbound", "outbound"}},
			},
			&huma.Param{Name: "trunk_id", In: "query", Schema: &huma.Schema{Type: "string", Format: "uuid"}},
		)

		httpapi.Route{
			ID:                "createCall",
			Method:            http.MethodPost,
			Path:              "/",
			Tag:               "Calls",
			OrganizationToken: true,
			Input:             CreateCall{},
			Output:            httpapi.Success[CallResponse]{},
			Status:            http.StatusCreated,
			Errors:            []int{409, 503},
			Parameters:        []*huma.Param{httpapi.IdempotencyKey()},
		}.RegisterOrganization(api, idempotency(http.HandlerFunc(h.Create)).ServeHTTP)

		httpapi.Route{
			ID:                "listCalls",
			Method:            http.MethodGet,
			Path:              "/",
			Tag:               "Calls",
			OrganizationToken: true,
			Output:            listquery.Result[CallResponse]{},
			Parameters:        filters,
		}.RegisterOrganization(api, h.List)

		httpapi.Route{
			ID:                "getCall",
			Method:            http.MethodGet,
			Path:              "/{id}",
			Tag:               "Calls",
			OrganizationToken: true,
			Output:            httpapi.Success[CallResponse]{},
			Parameters:        []*huma.Param{httpapi.UUIDPath("id")},
		}.RegisterOrganization(api, h.Get)

		httpapi.Route{
			ID:                "hangupCall",
			Method:            http.MethodPost,
			Path:              "/{id}/hangup",
			Tag:               "Calls",
			OrganizationToken: true,
			Output:            httpapi.Success[HangupResult]{},
			Errors:            []int{409, 503},
			Parameters:        []*huma.Param{httpapi.UUIDPath("id"), httpapi.IdempotencyKey()},
		}.RegisterOrganization(api, idempotency(http.HandlerFunc(h.Hangup)).ServeHTTP)
	})
}
