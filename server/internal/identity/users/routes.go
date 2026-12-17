package users

import "github.com/go-chi/chi/v5"

func RegisterRoutes(router chi.Router, handler *Handler) {
	router.Get("/me", handler.Profile)
	router.Patch("/me", handler.Profile)
}
