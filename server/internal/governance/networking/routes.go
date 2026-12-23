package networking

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
)

func RegisterRoutes(
	router chi.Router,
	config huma.Config,
	handler *Handler,
	auth func(http.Handler) http.Handler,
) {
	const prefix = "/network-policies"
	router.Route(prefix, func(r chi.Router) {
		r.Use(auth)
		api := httpapi.Mount(r, config, prefix)

		httpapi.Route{
			ID:                "createNetworkPolicy",
			Tag:               "Network policies",
			Method:            http.MethodPost,
			Path:              "/",
			OrganizationToken: true,
			Input:             CreateRequest{},
			Output:            httpapi.Success[Policy]{},
			Status:            http.StatusCreated,
			Errors:            []int{409},
		}.RegisterOrganization(api, handler.Create)

		httpapi.Route{
			ID:                "listNetworkPolicies",
			Tag:               "Network policies",
			Method:            http.MethodGet,
			Path:              "/",
			OrganizationToken: true,
			Output:            httpapi.Success[NetworkPolicyList]{},
		}.RegisterOrganization(api, handler.List)

		httpapi.Route{
			ID:                "updateNetworkPolicy",
			Tag:               "Network policies",
			Method:            http.MethodPatch,
			Path:              "/{network_policy_id}",
			OrganizationToken: true,
			Parameters:        []*huma.Param{httpapi.UUIDPath("network_policy_id")},
			Input:             UpdateRequest{},
			Output:            httpapi.Success[Policy]{},
			Errors:            []int{409},
		}.RegisterOrganization(api, handler.Update)

		httpapi.Route{
			ID:                "deleteNetworkPolicy",
			Tag:               "Network policies",
			Method:            http.MethodDelete,
			Path:              "/{network_policy_id}",
			OrganizationToken: true,
			Parameters:        []*huma.Param{httpapi.UUIDPath("network_policy_id")},
		}.RegisterOrganization(api, handler.Delete)
	})
}
