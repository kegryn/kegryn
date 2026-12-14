package checkout

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/billing/accounts"
	"github.com/kegryn/kegryn/server/pkg/helper"
	"github.com/kegryn/kegryn/server/pkg/httputil"
)

type Handler struct{ service *Service }

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	org, err := uuid.Parse(chi.URLParam(r, "organization_id"))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	req, err := helper.DecodeJSON[Request](r)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	link, err := h.service.Create(r.Context(), org, req)
	if errors.Is(err, ErrInvalidPlan) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if errors.Is(err, accounts.ErrConflict) {
		w.WriteHeader(http.StatusConflict)
		return
	}
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	httputil.Created(w, map[string]string{"url": link})
}
