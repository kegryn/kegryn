package members

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
	"github.com/kegryn/kegryn/server/pkg/listquery"
)

func RegisterRoutes(
	router chi.Router,
	config huma.Config,
	handler *Handler,
	authMiddleware func(http.Handler) http.Handler,
) {
	const prefix = "/organizations/{organization_id}/members"
	router.Route(prefix, func(r chi.Router) {
		r.Use(authMiddleware)

		api := httpapi.Mount(r, config, prefix)
		httpapi.Route{
			ID:         "addMember",
			Method:     http.MethodPost,
			Path:       "/",
			Tag:        "Members",
			Input:      AddMember{},
			Output:     httpapi.Success[Member]{},
			Status:     http.StatusCreated,
			Parameters: httpapi.OrganizationParams(),
			Errors:     []int{400, 404, 409},
		}.RegisterSession(api, handler.Add)

		filters := append(
			httpapi.OrganizationParams(),
			httpapi.PageParams("created_at", "role", "updated_at")...)
		filters = append(
			filters,
			&huma.Param{
				Name:   "role",
				In:     "query",
				Schema: &huma.Schema{Type: "string", Enum: []any{"owner", "admin", "member"}},
			},
		)
		httpapi.Route{
			ID:         "listMembers",
			Method:     http.MethodGet,
			Path:       "/",
			Tag:        "Members",
			Output:     listquery.Result[Member]{},
			Parameters: filters,
			Errors:     []int{400, 404},
		}.RegisterSession(api, handler.List)

		httpapi.Route{
			ID:         "getMember",
			Method:     http.MethodGet,
			Path:       "/{user_id}",
			Tag:        "Members",
			Output:     httpapi.Success[Member]{},
			Parameters: httpapi.OrganizationParams("user_id"),
			Errors:     []int{400, 404, 409},
		}.RegisterSession(api, handler.Get)

		httpapi.Route{
			ID:         "updateMemberRole",
			Method:     http.MethodPatch,
			Path:       "/{user_id}",
			Tag:        "Members",
			Input:      UpdateMemberRole{},
			Output:     httpapi.Success[Member]{},
			Parameters: httpapi.OrganizationParams("user_id"),
			Errors:     []int{400, 404, 409},
		}.RegisterSession(api, handler.Update)

		httpapi.Route{
			ID:         "removeMember",
			Method:     http.MethodDelete,
			Path:       "/{user_id}",
			Tag:        "Members",
			Parameters: httpapi.OrganizationParams("user_id"),
			Errors:     []int{400, 404, 409},
		}.RegisterSession(api, handler.Delete)
	})
}
