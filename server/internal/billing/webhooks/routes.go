package webhooks

import "github.com/go-chi/chi/v5"

func RegisterRoutes(r chi.Router, s Service, secret string) {
	r.Post("/v1/webhooks/paddle", handler(secret, s.Process))
}
