package sessions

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
	requireOrigin func(http.Handler) http.Handler,
	requireUser func(http.Handler) http.Handler,
) {
	api := httpapi.Mount(router.With(requireOrigin, requireUser), config, "")
	httpapi.Route{
		ID:         "listSessions",
		Method:     http.MethodGet,
		Path:       "/auth/sessions",
		Tag:        "Sessions",
		Security:   "session",
		Output:     SessionPage{},
		Parameters: sessionFilters(),
		Errors:     []int{400},
	}.Register(api, handler.List)
	httpapi.Route{
		ID:       "currentSession",
		Method:   http.MethodGet,
		Path:     "/auth/sessions/current",
		Tag:      "Sessions",
		Security: "session",
		Output:   Session{},
	}.Register(api, handler.Current)
	httpapi.Route{
		ID:       "revokeAllSessions",
		Method:   http.MethodDelete,
		Path:     "/auth/sessions",
		Tag:      "Sessions",
		Security: "session",
	}.Register(api, handler.LogoutAll)
	httpapi.Route{
		ID:       "logout",
		Method:   http.MethodDelete,
		Path:     "/auth/sessions/current",
		Tag:      "Sessions",
		Security: "session",
	}.Register(api, handler.Logout)
	httpapi.Route{
		ID:       "revokeSession",
		Method:   http.MethodDelete,
		Path:     "/auth/sessions/{id}",
		Tag:      "Sessions",
		Security: "session",
		Parameters: []*huma.Param{
			{Name: "id", In: "path", Required: true, Schema: &huma.Schema{Type: "string", Format: "uuid"}},
		},
		Errors: []int{400},
	}.Register(api, handler.Revoke)
}

func sessionFilters() []*huma.Param {
	return append(
		httpapi.PageParams("last_seen_at", "created_at", "expires_at", "authenticated_at"),
		&huma.Param{
			Name:   "authentication_method",
			In:     "query",
			Schema: &huma.Schema{Type: "string", Enum: []any{"password", "email_otp"}},
		},
	)
}
