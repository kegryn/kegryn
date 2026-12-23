package webrtc

import (
	"net/http"

	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
)

func RegisterRoutes(api httpapi.MountedAPI, h *Handler) {
	httpapi.Route{
		ID:                "issueICECredentials",
		Tag:               "WebRTC",
		OrganizationToken: true,
		Method:            http.MethodPost,
		Path:              "/ice-credentials",
		Output:            httpapi.Success[ICECredentials]{},
	}.RegisterOrganization(api, h.IssueICECredentials)
}
