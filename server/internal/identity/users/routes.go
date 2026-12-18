package users

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func RegisterRoutes(
	router chi.Router,
	handler *Handler,
	requireOrigin func(http.Handler) http.Handler,
	requireUser func(http.Handler) http.Handler,
) {
	r := router.With(requireOrigin, requireUser)

	r.Get("/users/me", handler.Profile)
	r.Patch("/users/me", handler.Profile)
	r.Delete("/users/me", handler.Delete)
	r.Post("/users/me/email", handler.ChangeEmail)
	r.Post("/users/me/email/resend", handler.ResendEmail)
	r.Post("/users/me/email/verify", handler.VerifyEmail)
}
