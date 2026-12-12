package agents

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func RegisterRoutes(r chi.Router, s *Service, access, userAccess func(string) func(http.Handler) http.Handler) {
	h := Handler{service: s, q: s.repository.queries}
	a := r.With(access("voice-agents"))
	a.Get("/agents", handle(h.list))
	a.Post("/agents", handle(h.create))
	a.Get("/agents/{id}", handle(h.get))
	a.Patch("/agents/{id}", handle(h.update))
	a.Delete("/agents/{id}", handle(h.archive))
	a.Post("/agents/{id}/versions", handle(h.publish))
	a.Get("/agents/{id}/versions", handle(h.versions))

	c := r.With(userAccess("credentials"))
	c.Post("/credentials", handle(h.createCredential))
	c.Get("/credentials", handle(h.credentials))
	c.Delete("/credentials/{id}", handle(h.revoke))

	n := r.With(access("numbers"))
	n.Get("/numbers/{id}/route", handle(h.route))
	n.Put("/numbers/{id}/route", handle(h.bind))
	n.Delete("/numbers/{id}/route", handle(h.unbind))
}
