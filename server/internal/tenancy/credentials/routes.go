package credentials

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
	"github.com/kegryn/kegryn/server/pkg/listquery"
)

func RegisterRoutes(router chi.Router, config huma.Config, h *Handler, auth func(http.Handler) http.Handler) {
	const prefix = "/organizations/{organization_id}/credentials"
	router.Route(prefix, func(r chi.Router) {
		r.Use(auth)
		api := httpapi.Mount(r, config, prefix)

		httpapi.Route{
			ID:         "createAPICredential",
			Tag:        "API credentials",
			Method:     http.MethodPost,
			Path:       "/",
			Parameters: httpapi.OrganizationParams(),
			Input:      CreateAPICredential{},
			Output:     httpapi.Success[CreatedCredential]{},
			Status:     http.StatusCreated,
			Errors:     []int{400, 404, 409},
		}.RegisterSession(api, h.Create)

		httpapi.Route{
			ID:     "listAPICredentials",
			Tag:    "API credentials",
			Method: http.MethodGet,
			Path:   "/",
			Parameters: append(
				append(
					httpapi.OrganizationParams(),
					httpapi.PageParams("created_at", "name", "last_used_at", "expires_at")...),
				&huma.Param{Name: "disabled", In: "query", Schema: &huma.Schema{Type: "boolean"}},
				&huma.Param{Name: "search", In: "query", Schema: &huma.Schema{Type: "string"}},
			),
			Output: listquery.Result[Credential]{},
			Errors: []int{400, 404, 409},
		}.RegisterSession(api, h.List)

		httpapi.Route{
			ID:         "getAPICredential",
			Tag:        "API credentials",
			Method:     http.MethodGet,
			Path:       "/{credential_id}",
			Parameters: httpapi.OrganizationParams("credential_id"),
			Output:     httpapi.Success[Credential]{},
			Errors:     []int{400, 404, 409},
		}.RegisterSession(api, h.Get)

		httpapi.Route{
			ID:         "updateAPICredential",
			Tag:        "API credentials",
			Method:     http.MethodPatch,
			Path:       "/{credential_id}",
			Parameters: httpapi.OrganizationParams("credential_id"),
			Input:      UpdateAPICredential{},
			Output:     httpapi.Success[Credential]{},
			Errors:     []int{400, 404, 409},
		}.RegisterSession(api, h.Update)

		httpapi.Route{
			ID:         "disableAPICredential",
			Tag:        "API credentials",
			Method:     http.MethodDelete,
			Path:       "/{credential_id}",
			Parameters: httpapi.OrganizationParams("credential_id"),
			Errors:     []int{400, 404, 409},
		}.RegisterSession(api, h.Disable)
	})
}
