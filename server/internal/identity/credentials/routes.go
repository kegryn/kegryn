package credentials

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

	r.Get("/users/credentials", handler.List)
	r.Post("/users/credentials/password", handler.SetPassword)
	r.Put("/users/credentials/password", handler.SetPassword)
}
