package webhooks

import (
	"encoding/json"
	"io"
	"net/http"
)

type Handler struct {
	Service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{Service: service}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	if !h.Service.client.VerifyWebhook(r) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	body, err := io.ReadAll(r.Body)
	var event Event
	if err != nil || json.Unmarshal(body, &event) != nil || event.ID == "" || event.Type == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if err = h.Service.Process(r.Context(), event); err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusOK)
}
