package organization

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
)

const route = "/organizations"

func RegisterRoutes(
	router chi.Router,
	config huma.Config,
	handler *Handler,
	authMiddleware func(http.Handler) http.Handler,
	organizationAccess func(http.Handler) http.Handler,
) {
	router.Route(route, func(r chi.Router) {
		r.Use(authMiddleware)

		api := httpapi.Mount(r, config, route)
		httpapi.Route{
			ID:     "createOrganization",
			Method: http.MethodPost,
			Path:   "/",
			Tag:    "Organizations",
			Input:  CreateOrganization{},
			Output: httpapi.Success[Organization]{},
			Status: http.StatusCreated,
			Errors: []int{400},
		}.RegisterSession(api, handler.Create)

		huma.Register(api, huma.Operation{
			OperationID: "listOrganizations",
			Method:      http.MethodGet,
			Path:        "/",
			Summary:     "List active organizations for the signed-in user",
			Tags:        []string{"Organizations"},
			Security:    []map[string][]string{{"session": {}}},
			Errors:      []int{http.StatusUnauthorized},
		}, handler.List)

		scoped := httpapi.Mount(r.With(organizationAccess), config, route)
		httpapi.Route{
			ID:         "getOrganization",
			Method:     http.MethodGet,
			Path:       "/{organization_id}",
			Tag:        "Organizations",
			Output:     httpapi.Success[Organization]{},
			Parameters: httpapi.OrganizationParams(),
			Errors:     []int{400, 404},
		}.RegisterSession(scoped, handler.Get)

		httpapi.Route{
			ID:         "updateOrganization",
			Method:     http.MethodPatch,
			Path:       "/{organization_id}",
			Tag:        "Organizations",
			Input:      UpdateOrganization{},
			Output:     httpapi.Success[Organization]{},
			Parameters: httpapi.OrganizationParams(),
			Errors:     []int{400, 404},
		}.RegisterSession(scoped, handler.Update)

		httpapi.Route{
			ID:         "transferOwnership",
			Method:     http.MethodPost,
			Path:       "/{organization_id}/transfer",
			Tag:        "Organizations",
			Summary:    "Transfer ownership to an active member with recent owner authentication",
			Input:      TransferOwnership{},
			Parameters: httpapi.OrganizationParams(),
			Errors:     []int{400, 404, 409},
		}.RegisterSession(scoped, handler.Transfer)

		httpapi.Route{
			ID:         "deleteOrganization",
			Method:     http.MethodDelete,
			Path:       "/{organization_id}",
			Tag:        "Organizations",
			Parameters: httpapi.OrganizationParams(),
			Errors:     []int{400, 404},
		}.RegisterSession(scoped, handler.Delete)
	})
}
