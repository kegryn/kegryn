package challenges

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func RegisterRoutes(
	router chi.Router,
	action func(string) http.HandlerFunc,
	requireOrigin func(http.Handler) http.Handler,
) {
	r := router.With(requireOrigin)

	r.Post("/auth/challenges", action("otp"))
	r.Post("/auth/challenges/verify", action("verify"))
	r.Post("/auth/challenges/resend", action("resend"))
}
