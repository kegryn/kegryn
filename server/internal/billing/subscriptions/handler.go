package subscriptions

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/integrations/paddle"
	"github.com/kegryn/kegryn/server/pkg/helper"
	"github.com/kegryn/kegryn/server/pkg/httputil"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) SetConcurrency(w http.ResponseWriter, r *http.Request, org uuid.UUID) {
	var body LineRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	dec.DisallowUnknownFields()
	if dec.Decode(&body) != nil || dec.Decode(new(any)) != io.EOF || body.ExtraLines == nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	h.apply(w, r, org, ChangeRequest{
		Action:     "concurrency",
		ExtraLines: *body.ExtraLines,
	})
}

func (h *Handler) ChangePlan(w http.ResponseWriter, r *http.Request, org uuid.UUID) {
	req, err := helper.DecodeJSON[ChangeRequest](r)
	if err != nil ||
		(req.Plan != plans.Starter && req.Plan != plans.Growth) ||
		(req.Action != "" && req.Action != "change_plan") {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	req.Action = "change_plan"
	h.apply(w, r, org, req)
}

func (h *Handler) Cancel(w http.ResponseWriter, r *http.Request, org uuid.UUID) {
	h.apply(w, r, org, ChangeRequest{Action: "cancel"})
}

func (h *Handler) Pause(w http.ResponseWriter, r *http.Request, org uuid.UUID) {
	h.apply(w, r, org, ChangeRequest{Action: "pause"})
}

func (h *Handler) Resume(w http.ResponseWriter, r *http.Request, org uuid.UUID) {
	h.apply(w, r, org, ChangeRequest{Action: "resume"})
}

func (h *Handler) apply(w http.ResponseWriter, r *http.Request, org uuid.UUID, req ChangeRequest) {
	err := h.service.Change(r.Context(), org, req)
	switch {
	case errors.Is(err, ErrInvalid):
		w.WriteHeader(http.StatusBadRequest)
	case errors.Is(err, pgx.ErrNoRows),
		errors.Is(err, ErrConflict),
		errors.Is(err, paddle.ErrSubscriptionChanged):
		w.WriteHeader(http.StatusConflict)
	case err != nil:
		w.WriteHeader(http.StatusBadGateway)
	default:
		w.WriteHeader(http.StatusAccepted)
	}
}

func (h *Handler) Portal(w http.ResponseWriter, r *http.Request, org uuid.UUID) {
	link, err := h.service.Portal(r.Context(), org)
	switch {
	case errors.Is(err, ErrConflict):
		w.WriteHeader(http.StatusConflict)
	case errors.Is(err, ErrPortal):
		w.WriteHeader(http.StatusBadGateway)
	case err != nil:
		w.WriteHeader(http.StatusInternalServerError)
	default:
		httputil.OK(w, map[string]string{"url": link})
	}
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request, org uuid.UUID) {
	sub, err := h.service.Current(r.Context(), org)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	httputil.OK(w, map[string]any{"subscription": sub})
}
