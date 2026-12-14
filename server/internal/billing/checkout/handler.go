package checkout

import (
	"context"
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
	serve(w, r, h.service.Create)
}

func (h *Handler) TopUp(w http.ResponseWriter, r *http.Request) {
	serve(w, r, h.service.TopUp)
}

func serve[T any](w http.ResponseWriter, r *http.Request, create func(context.Context, uuid.UUID, T) (string, error)) {
	org, err := uuid.Parse(chi.URLParam(r, "organization_id"))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	req, err := helper.DecodeJSON[T](r)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	link, err := create(r.Context(), org, req)
	if errors.Is(err, ErrInvalidPlan) || errors.Is(err, ErrInvalidTopUp) {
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
