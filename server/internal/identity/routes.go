package identity

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/identity/users"
)

func RegisterRoutes(
	router chi.Router,
	module *Module,
	requireUser func(http.Handler) http.Handler,
) {
	users.RegisterRoutes(router, module.Users.Handler, requireUser)
}
