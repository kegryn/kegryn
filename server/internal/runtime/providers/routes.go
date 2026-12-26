package providers

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
	"github.com/kegryn/kegryn/server/pkg/listquery"
)

func RegisterRoutes(
	router chi.Router,
	s *Service,
	auth, credentialAuth func(http.Handler) http.Handler,
) {
	api := httpapi.Mount(router.With(auth), "")
	credentials := httpapi.Mount(router.With(credentialAuth), "")
	h := Handler{service: s}
	search := &huma.Param{
		Name:   "search",
		In:     "query",
		Schema: &huma.Schema{Type: "string", MaxLength: new(128)},
	}
	catalog := append(
		httpapi.SortableParams("name"),
		search,
		&huma.Param{
			Name:   "role",
			In:     "query",
			Schema: &huma.Schema{Type: "string", Enum: []any{"stt", "llm", "tts"}},
		},
	)
	httpapi.Route{
		ID:                "listProviders",
		Method:            http.MethodGet,
		Path:              "/providers",
		Tag:               "Providers",
		OrganizationToken: true,
		Output:            listquery.Result[Provider]{},
		Parameters:        catalog,
		Errors:            []int{503},
	}.RegisterOrganization(api, h.Catalog)

	httpapi.Route{
		ID:     "verifyModels",
		Method: http.MethodPost,
		Path:   "/providers/verify-models",
		Tag:    "Providers",
		Input:  ModelConfiguration{},
		Errors: []int{503},
	}.RegisterOrganization(credentials, h.VerifyModels)

	filters := append(httpapi.PageParams("created_at", "name", "provider", "verified_at"), search,
		&huma.Param{Name: "provider", In: "query", Schema: &huma.Schema{Type: "string", MaxLength: new(64)}},
	)
	httpapi.Route{
		ID:         "listProviderCredentials",
		Method:     http.MethodGet,
		Path:       "/provider-credentials",
		Tag:        "Providers",
		Output:     listquery.Result[ListedCredential]{},
		Parameters: filters,
	}.RegisterOrganization(credentials, h.List)

	httpapi.Route{
		ID:     "createProviderCredential",
		Method: http.MethodPost,
		Path:   "/provider-credentials",
		Tag:    "Providers",
		Input:  CredentialRequest{},
		Output: httpapi.Success[ProviderCredential]{},
		Status: http.StatusCreated,
		Errors: []int{409, 503},
	}.RegisterOrganization(credentials, h.Create)

	httpapi.Route{
		ID:         "verifyProviderCredential",
		Method:     http.MethodPost,
		Path:       "/provider-credentials/{credential_id}/verify",
		Tag:        "Providers",
		Parameters: []*huma.Param{httpapi.UUIDPath("credential_id")},
		Errors:     []int{409, 503},
	}.RegisterOrganization(credentials, h.Verify)

	httpapi.Route{
		ID:         "rotateProviderCredential",
		Method:     http.MethodPost,
		Path:       "/provider-credentials/{credential_id}/rotate",
		Tag:        "Providers",
		Input:      RotationRequest{},
		Parameters: []*huma.Param{httpapi.UUIDPath("credential_id")},
		Errors:     []int{409, 503},
	}.RegisterOrganization(credentials, h.Rotate)

	httpapi.Route{
		ID:         "revokeProviderCredential",
		Method:     http.MethodDelete,
		Path:       "/provider-credentials/{credential_id}",
		Tag:        "Providers",
		Parameters: []*huma.Param{httpapi.UUIDPath("credential_id")},
	}.RegisterOrganization(credentials, h.Revoke)
}
