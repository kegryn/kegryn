package actions

import (
	"github.com/go-chi/chi/v5"
)

func RegisterRoutes(r chi.Router, service *Service) {
	h := &Handler{service: service}
	r.Get("/agents/{id}/actions", h.permissions)
	r.Put("/agents/{id}/actions/{name}", h.permissions)
	r.Get("/sessions/{id}/actions/{name}/simulate", h.simulate)
	r.Get("/actions/approvals", h.pending)
	r.Post("/actions/approvals/{id}", h.decide)
	r.Get("/calls/{id}/actions/timeline", h.report)
	r.Get("/calls/{id}/actions/receipts", h.report)
	r.Get("/actions/audit.ndjson", h.report)
}
