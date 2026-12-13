package providers

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func RegisterRoutes(
	r chi.Router,
	s *Service,
	agentAccess, credentialAccess func(http.Handler) http.Handler,
) {
	h := Handler{service: s}

	r.With(agentAccess).Get("/providers", h.Catalog)

	r.Route("/provider-credentials", func(r chi.Router) {
		r.Use(credentialAccess)
		r.Get("/", h.List)
		r.Post("/", h.Create)
		r.Post("/{credential_id}/verify", h.Verify)
		r.Post("/{credential_id}/rotate", h.Rotate)
		r.Delete("/{credential_id}", h.Revoke)
	})
}
