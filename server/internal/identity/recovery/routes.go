package recovery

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

	r.Post("/auth/recovery", action("recover"))
	r.Post("/auth/recovery/reset", action("reset"))
}
