package recovery

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func RegisterRoutes(router chi.Router, action func(string) http.HandlerFunc) {
	router.Post("/recovery", action("recover"))
	router.Post("/recovery/reset", action("reset"))
}
