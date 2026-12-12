package sessions

import "github.com/go-chi/chi/v5"

func RegisterRoutes(r chi.Router, c *Controller) {
	r.Get("/sessions/{id}", c.handleSession)
	r.Post("/sessions/{id}/stop", c.handleSession)
}
