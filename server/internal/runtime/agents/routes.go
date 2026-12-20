package agents

import "github.com/go-chi/chi/v5"

func RegisterRoutes(r chi.Router, s *Service) {
	h := Handler{
		service: s,
		q:       s.repository.queries,
	}

	r.Get("/agents", h.list)
	r.Post("/agents", handle(h.save))
	r.Get("/agents/{id}", handle(h.get))
	r.Patch("/agents/{id}", handle(h.save))
	r.Delete("/agents/{id}", handle(h.archive))
}
