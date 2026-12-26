package webrtc

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
)

func RegisterRoutes(router chi.Router, h *Handler, auth func(http.Handler) http.Handler) {
	const prefix = "/webrtc"
	router.Route(prefix, func(r chi.Router) {
		r.Use(auth)
		api := httpapi.Mount(r, prefix)
		httpapi.Route{
			ID:                "issueICECredentials",
			Tag:               "WebRTC",
			OrganizationToken: true,
			Method:            http.MethodPost,
			Path:              "/ice-credentials",
			Output:            httpapi.Success[ICECredentials]{},
		}.RegisterOrganization(api, h.IssueICECredentials)
	})
}
