package credentials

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
		ID:       "listCredentials",
		Method:   http.MethodGet,
		Path:     "/users/credentials",
		Tag:      "Credentials",
		Security: "session",
		Output:   Methods{},
	}.Register(api, handler.List)
	httpapi.Route{
		ID:       "createPassword",
		Method:   http.MethodPost,
		Path:     "/users/credentials/password",
		Tag:      "Credentials",
		Security: "session",
		Input:    CreatePassword{},
		Errors:   []int{400, 409, 422},
	}.Register(api, handler.SetPassword)
	httpapi.Route{
		ID:       "replacePassword",
		Method:   http.MethodPut,
		Path:     "/users/credentials/password",
		Tag:      "Credentials",
		Security: "session",
		Input:    PasswordInput{},
		Errors:   []int{400, 409, 422},
	}.Register(api, handler.SetPassword)
}
