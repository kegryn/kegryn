package subscriptions

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/billing/accounts"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/pkg/helper"
	"github.com/kegryn/kegryn/server/pkg/httputil"
)

type Handler struct{ service *Service }

func NewHandler(s *Service) *Handler { return &Handler{service: s} }

func (h *Handler) Change(w http.ResponseWriter, r *http.Request) {
	req, err := helper.DecodeJSON[ChangeRequest](r)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	h.apply(w, r, req)
}

func (h *Handler) ChangePlan(w http.ResponseWriter, r *http.Request) {
	req, err := helper.DecodeJSON[ChangeRequest](r)
	if err != nil || (req.Plan != plans.Starter && req.Plan != plans.Growth) || (req.Action != "" && req.Action != "change_plan") {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	req.Action = "change_plan"
	h.apply(w, r, req)
}

func (h *Handler) Cancel(w http.ResponseWriter, r *http.Request) {
	h.apply(w, r, ChangeRequest{Action: "cancel"})
}

func (h *Handler) apply(w http.ResponseWriter, r *http.Request, req ChangeRequest) {
	org, err := accounts.OrganizationID(r)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	err = h.service.Change(r.Context(), org, req)
	switch {
	case errors.Is(err, ErrInvalid):
		w.WriteHeader(http.StatusBadRequest)
	case errors.Is(err, pgx.ErrNoRows), errors.Is(err, ErrConflict):
		w.WriteHeader(http.StatusConflict)
	case err != nil:
		w.WriteHeader(http.StatusBadGateway)
	default:
		w.WriteHeader(http.StatusAccepted)
	}
}

func (h *Handler) Portal(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	org, err := accounts.OrganizationID(r)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	account, err := h.service.q.GetBillingAccount(r.Context(), sqlc.GetBillingAccountParams{OrganizationID: org})
	if errors.Is(err, pgx.ErrNoRows) || err == nil && account.PaddleCustomerID == nil {
		w.WriteHeader(http.StatusConflict)
		return
	}
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	link, err := h.service.client.Portal(r.Context(), *account.PaddleCustomerID)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	httputil.OK(w, map[string]string{"url": link})
}
