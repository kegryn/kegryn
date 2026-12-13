package tools

import "github.com/go-chi/chi/v5"

func RegisterRoutes(r chi.Router, s *Service) {
	h := Handler{service: s}
	r.Get("/agents/{id}/tools", h.permissions)
	r.Put("/agents/{id}/tools/{name}", h.permissions)
}
