package authentication

import "github.com/go-chi/chi/v5"

func RegisterRoutes(router chi.Router, handler *Handler) {
	router.Post("/flows", handler.Action("start"))
	router.Get("/flows/current", handler.Current)
	router.Post("/flows/identify", handler.Action("identify"))
	router.Post("/flows/method", handler.Action("method"))
	router.Post("/flows/password", handler.Action("authenticate"))
	router.Post("/flows/register", handler.Action("register"))
	router.Delete("/flows/current", handler.Action("cancel"))
	router.Post("/exchange", handler.Action("exchange"))
}
