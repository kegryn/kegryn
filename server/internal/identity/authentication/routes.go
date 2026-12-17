package authentication

import "github.com/go-chi/chi/v5"

func RegisterRoutes(router chi.Router, handler *Handler) {
	router.Post("/flows", handler.Action("start"))
	router.Post("/flows/identify", handler.Action("identify"))
	router.Post("/flows/password", handler.Action("password"))
	router.Post("/flows/cancel", handler.Action("cancel"))
	router.Post("/password", handler.Action("authenticate"))
	router.Post("/register", handler.Action("register"))
	router.Post("/exchange", handler.Action("exchange"))
}
