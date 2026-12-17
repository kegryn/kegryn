package credentials

import "github.com/go-chi/chi/v5"

func RegisterRoutes(router chi.Router, handler *Handler) {
	router.Get("/credentials", handler.List)
	router.Post("/credentials/password", handler.SetPassword)
	router.Put("/credentials/password", handler.SetPassword)
}
