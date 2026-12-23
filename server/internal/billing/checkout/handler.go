package checkout

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/billing/accounts"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
	"github.com/kegryn/kegryn/server/pkg/apperror"
	"github.com/kegryn/kegryn/server/pkg/httputil"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Checkout(w http.ResponseWriter, r *http.Request, org uuid.UUID) {
	serve(w, r, org, h.service.Create)
}

func (h *Handler) TopUp(w http.ResponseWriter, r *http.Request, org uuid.UUID) {
	serve(w, r, org, h.service.TopUp)
}

func serve[T any](
	w http.ResponseWriter,
	r *http.Request,
	org uuid.UUID,
	create func(context.Context, uuid.UUID, T) (string, error),
) {
	req := httpapi.Decode[T](w, r, 1024)
	if req == nil {
		httputil.Error(w, apperror.NewBadRequest("invalid request body"))
		return
	}
	link, err := create(r.Context(), org, *req)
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
	httputil.Created(w, accounts.BillingLink{URL: link})
}
