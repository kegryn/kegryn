package numbers

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func RegisterRoutes(
	router chi.Router,
	handler *Handler,
	auth func(http.Handler) http.Handler,
	idempotency func(http.Handler) http.Handler,
) {
	router.Route("/numbers", func(r chi.Router) {
		r.Use(auth)
		r.With(idempotency).Post("/", handler.Create)
		r.Get("/", handler.List)
		r.Get("/{number_id}", handler.Get)
		r.Patch("/{number_id}", handler.Update)
		r.Patch("/{number_id}/trunk", handler.SetTrunk)
		r.Get("/{number_id}/agent", handler.GetAgent)
		r.Put("/{number_id}/agent", handler.SetAgent)
		r.Delete("/{number_id}/agent", handler.RemoveAgent)
		r.Delete("/{number_id}", handler.Delete)
	})
}
