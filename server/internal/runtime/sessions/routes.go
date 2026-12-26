package sessions

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
)

func RegisterRoutes(router chi.Router, h *Controller, auth func(http.Handler) http.Handler) {
	api := httpapi.Mount(router.With(auth), "")
	httpapi.Route{
		ID:                "getRuntimeSession",
		Tag:               "Runtime sessions",
		OrganizationToken: true,
		Method:            http.MethodGet,
		Path:              "/sessions/{id}",
		Parameters:        []*huma.Param{httpapi.UUIDPath("id")},
		Output:            httpapi.Success[RuntimeSession]{},
	}.RegisterOrganization(api, h.handleSession)

	httpapi.Route{
		ID:                "stopRuntimeSession",
		Tag:               "Runtime sessions",
		OrganizationToken: true,
		Method:            http.MethodPost,
		Path:              "/sessions/{id}/stop",
		Parameters:        []*huma.Param{httpapi.UUIDPath("id")},
		Input:             StopRuntimeSession{},
		Errors:            []int{409},
		Output:            httpapi.Success[RuntimeSession]{},
	}.RegisterOrganization(api, h.handleSession)
}
