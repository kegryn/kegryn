package agents

import "github.com/go-chi/chi/v5"

func RegisterRoutes(r chi.Router, s *Service) {
	h := Handler{service: s, q: s.repository.queries}

	r.Get("/agents", handle(h.list))
	r.Post("/agents", handle(h.create))
	r.Get("/agents/{id}", handle(h.get))
	r.Patch("/agents/{id}", handle(h.update))
	r.Delete("/agents/{id}", handle(h.archive))
	r.Post("/agents/{id}/versions", handle(h.publish))
	r.Get("/agents/{id}/versions", handle(h.versions))
}
