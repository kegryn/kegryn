package challenges

import "github.com/go-chi/chi/v5"

func RegisterRoutes(router chi.Router, handler *Handler) {
	router.Post("/challenges", handler.Create)
	router.Post("/challenges/verify", handler.Verify)
	router.Post("/challenges/resend", handler.Resend)
}
