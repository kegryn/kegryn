package invitations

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
	requireSession, requireMembers func(http.Handler) http.Handler,
) {
	const prefix = "/organizations/{organization_id}/invitations"
	router.Route(prefix, func(r chi.Router) {
		r.Use(requireMembers)
		api := httpapi.Mount(r, config, prefix)
		httpapi.Route{
			ID:         "createInvitation",
			Method:     http.MethodPost,
			Path:       "/",
			Tag:        "Invitations",
			Input:      CreateInvitation{},
			Output:     httpapi.Success[Invitation]{},
			Status:     http.StatusCreated,
			Parameters: httpapi.OrganizationParams(),
			Errors:     []int{400, 404, 409, 503},
		}.RegisterSession(api, handler.Create)

		filters := append(
			httpapi.OrganizationParams(),
			httpapi.PageParams("created_at", "role", "email", "expires_at")...)
		filters = append(
			filters,
			&huma.Param{
				Name:   "role",
				In:     "query",
				Schema: &huma.Schema{Type: "string", Enum: []any{"admin", "member"}},
			},
		)
		filters = append(
			filters,
			&huma.Param{
				Name:   "search",
				In:     "query",
				Schema: &huma.Schema{Type: "string", MaxLength: new(128)},
			},
		)
		httpapi.Route{
			ID:         "listInvitations",
			Method:     http.MethodGet,
			Path:       "/",
			Tag:        "Invitations",
			Output:     listquery.Result[Invitation]{},
			Parameters: filters,
			Errors:     []int{400, 404},
		}.RegisterSession(api, handler.List)

		httpapi.Route{
			ID:         "revokeInvitation",
			Method:     http.MethodDelete,
			Path:       "/{invitation_id}",
			Tag:        "Invitations",
			Parameters: httpapi.OrganizationParams("invitation_id"),
			Errors:     []int{400, 404},
		}.RegisterSession(api, handler.Revoke)
	})
	api := httpapi.Mount(router.With(requireSession), config, "")
	httpapi.Route{
		ID:     "acceptInvitation",
		Method: http.MethodPost,
		Path:   "/invitations/accept",
		Tag:    "Invitations",
		Input:  AcceptInvitation{},
		Errors: []int{400, 404, 409},
	}.RegisterSession(api, handler.Accept)
}
