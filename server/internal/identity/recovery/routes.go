package recovery

import "github.com/go-chi/chi/v5"

func RegisterRoutes(router chi.Router, handler *Handler) {
	router.Post("/recovery", handler.Start)
	router.Post("/recovery/reset", handler.Reset)
}
