package sessions

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
)

func RegisterRoutes(api httpapi.MountedAPI, h *Controller) {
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
