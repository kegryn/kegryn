package sessions

import "github.com/go-chi/chi/v5"

func RegisterRoutes(router chi.Router, handler *Handler) {
	router.Post("/sessions", handler.List)
	router.Post("/revoke", handler.Revoke)
	router.Post("/logout", handler.Logout)
	router.Post("/logout-all", handler.LogoutAll)
}
