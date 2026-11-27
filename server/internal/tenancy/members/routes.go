package members

import (
	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/identity/auth"
)

func RegisterRoutes(router chi.Router, service *Service, authService *auth.Service) {
	handler := NewHandler(service)

	router.Route("/tenants/{tenant_id}/members", func(r chi.Router) {
		r.Use(auth.RequireSession(authService))
		r.Get("/", handler.List)
		r.Get("/{user_id}", handler.Get)
		r.Patch("/{user_id}", handler.UpdateRole)
		r.Delete("/{user_id}", handler.Remove)
	})
}
