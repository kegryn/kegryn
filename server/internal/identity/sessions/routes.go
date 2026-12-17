package sessions

import "github.com/go-chi/chi/v5"

func RegisterRoutes(router chi.Router, handler *Handler) {
	router.Get("/sessions", handler.List)
	router.Get("/sessions/current", handler.Current)
	router.Delete("/sessions", handler.LogoutAll)
	router.Delete("/sessions/current", handler.Logout)
	router.Delete("/sessions/{id}", handler.Revoke)
}
