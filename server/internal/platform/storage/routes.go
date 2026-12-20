package storage

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func RegisterRoutes(router chi.Router, handler *Handler, auth func(http.Handler) http.Handler) {
	router.Route("/storage", func(r chi.Router) {
		r.Use(auth)
		r.Get("/", handler.List)
		r.Post("/", handler.Create)
		r.Get("/{storage_integration_id}", handler.Get)
		r.Put("/{storage_integration_id}/recording", handler.SetRecordingPolicy)
		r.Put("/{storage_integration_id}/credentials", handler.RotateCredentials)
		r.Post("/{storage_integration_id}/test", handler.Test)
	})
}
