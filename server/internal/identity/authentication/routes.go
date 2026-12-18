package authentication

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func RegisterRoutes(
	router chi.Router,
	handler *Handler,
	requireOrigin func(http.Handler) http.Handler,
) {
	r := router.With(requireOrigin)

	r.Post("/auth/flows", handler.Action("start"))
	r.Get("/auth/flows/current", handler.Current)
	r.Post("/auth/flows/identify", handler.Action("identify"))
	r.Post("/auth/flows/method", handler.Action("method"))
	r.Post("/auth/flows/password", handler.Action("authenticate"))
	r.Post("/auth/flows/register", handler.Action("register"))
	r.Delete("/auth/flows/current", handler.Action("cancel"))
}
