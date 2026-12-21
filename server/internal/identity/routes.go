package identity

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"

	"github.com/kegryn/kegryn/server/internal/identity/authentication"
	"github.com/kegryn/kegryn/server/internal/identity/challenges"
	"github.com/kegryn/kegryn/server/internal/identity/credentials"
	"github.com/kegryn/kegryn/server/internal/identity/recovery"
	"github.com/kegryn/kegryn/server/internal/identity/sessions"
	"github.com/kegryn/kegryn/server/internal/identity/users"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
)

func Contracts() huma.Config {
	return httpapi.New(sessions.Cookie, authentication.FlowCookie)
}

func RegisterRoutes(
	router chi.Router,
	config huma.Config,
	module *Module,
	requireUser func(http.Handler) http.Handler,
) {
	router = router.With(module.Auth.AuditFailures)

	authentication.RegisterRoutes(
		router,
		config,
		module.Auth,
		module.Auth.RequireOrigin,
	)

	challenges.RegisterRoutes(
		router,
		config,
		module.Auth.RegisterAction,
		module.Auth.RequireOrigin,
	)

	recovery.RegisterRoutes(
		router,
		config,
		module.Auth.RegisterAction,
		module.Auth.RequireOrigin,
	)

	sessions.RegisterRoutes(
		router,
		config,
		module.Sessions,
		module.Auth.RequireOrigin,
		requireUser,
	)

	credentials.RegisterRoutes(
		router,
		config,
		module.Credentials,
		module.Auth.RequireOrigin,
		requireUser,
	)

	users.RegisterRoutes(
		router,
		config,
		module.Profile,
		module.Auth.RequireOrigin,
		requireUser,
	)
}
