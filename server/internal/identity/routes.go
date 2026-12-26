package identity

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/kegryn/kegryn/server/internal/identity/authentication"
	"github.com/kegryn/kegryn/server/internal/identity/challenges"
	"github.com/kegryn/kegryn/server/internal/identity/credentials"
	"github.com/kegryn/kegryn/server/internal/identity/recovery"
	"github.com/kegryn/kegryn/server/internal/identity/sessions"
	"github.com/kegryn/kegryn/server/internal/identity/users"
)

func RegisterRoutes(
	router chi.Router,
	module *Module,
	requireUser func(http.Handler) http.Handler,
) {
	router = router.With(module.Auth.AuditFailures)

	authentication.RegisterRoutes(
		router,
		module.Auth,
		module.Auth.RequireOrigin,
	)

	challenges.RegisterRoutes(
		router,
		module.Auth.RegisterAction,
		module.Auth.RequireOrigin,
	)

	recovery.RegisterRoutes(
		router,
		module.Auth.RegisterAction,
		module.Auth.RequireOrigin,
	)

	sessions.RegisterRoutes(
		router,
		module.Sessions,
		module.Auth.RequireOrigin,
		requireUser,
	)

	credentials.RegisterRoutes(
		router,
		module.Credentials,
		module.Auth.RequireOrigin,
		requireUser,
	)

	users.RegisterRoutes(
		router,
		module.Profile,
		module.Auth.RequireOrigin,
		requireUser,
	)
}
