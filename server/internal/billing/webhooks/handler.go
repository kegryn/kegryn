package webhooks

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/kegryn/kegryn/server/internal/integrations/paddle"
)

type Handler struct {
	client  *paddle.Client
	service *Service
}

func NewHandler(client *paddle.Client, service *Service) *Handler {
	return &Handler{client: client, service: service}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !h.client.VerifyWebhook(r) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	body, err := io.ReadAll(r.Body)
	var event Event
	if err != nil || json.Unmarshal(body, &event) != nil || event.ID == "" || event.Type == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if err = h.service.Process(r.Context(), event); err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusOK)
}
