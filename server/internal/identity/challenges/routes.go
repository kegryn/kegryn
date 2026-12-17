package challenges

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func RegisterRoutes(router chi.Router, action func(string) http.HandlerFunc) {
	router.Post("/challenges", action("otp"))
	router.Post("/challenges/verify", action("verify"))
	router.Post("/challenges/resend", action("resend"))
}
