package sessions

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func RegisterRoutes(
	router chi.Router,
	handler *Handler,
	requireOrigin func(http.Handler) http.Handler,
	requireUser func(http.Handler) http.Handler,
) {
	r := router.With(requireOrigin, requireUser)

	r.Get("/auth/sessions", handler.List)
	r.Get("/auth/sessions/current", handler.Current)
	r.Delete("/auth/sessions", handler.LogoutAll)
	r.Delete("/auth/sessions/current", handler.Logout)
	r.Delete("/auth/sessions/{id}", handler.Revoke)
}
