package calls

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func RegisterRoutes(
	router chi.Router,
	handler *Handler,
	authMiddleware func(http.Handler) http.Handler,
	idempotency func(http.Handler) http.Handler,
) {
	router.Route("/calls", func(r chi.Router) {
		r.Use(authMiddleware)

		r.With(idempotency).Post("/", handler.Create)
		r.Get("/", handler.List)

		r.Get("/{id}", handler.Get)
		r.Get("/{id}/trace", handler.ExportTrace)
		r.With(idempotency).Post("/{id}/hangup", handler.Hangup)
	})
}
