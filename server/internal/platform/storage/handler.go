package storage

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/platform/middleware"
	"github.com/kegryn/kegryn/server/pkg/apperror"
	"github.com/kegryn/kegryn/server/pkg/helper"
	"github.com/kegryn/kegryn/server/pkg/httputil"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	org, ok := middleware.OrganizationIDFromContext(r.Context())
	if !ok {
		httputil.Error(w, apperror.NewBadRequest("organization context required"))
		return
	}
	input, err := helper.DecodeJSON[CreateRequest](r)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	row, err := h.service.Create(r.Context(), org, input)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	httputil.Created(w, row)
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	org, ok := middleware.OrganizationIDFromContext(r.Context())
	if !ok {
		httputil.Error(w, apperror.NewBadRequest("organization context required"))
		return
	}
	rows, err := h.service.List(r.Context(), org)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	httputil.OK(w, map[string]any{"storage_integrations": rows})
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	org, id, err := integrationIDs(r)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	integration, err := h.service.Get(r.Context(), org, id)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	httputil.OK(w, integration)
}

func (h *Handler) RotateCredentials(w http.ResponseWriter, r *http.Request) {
	org, id, err := integrationIDs(r)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	var input Credentials
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil || decoder.Decode(new(any)) != io.EOF {
		httputil.Error(w, apperror.NewBadRequest("invalid storage credentials body"))
		return
	}
	finishUpdate(w, h.service.RotateCredentials(r.Context(), org, id, input))
}

func (h *Handler) Test(w http.ResponseWriter, r *http.Request) {
	org, id, err := integrationIDs(r)
	if err == nil {
		err = h.service.Test(r.Context(), org, id)
	}
	finishUpdate(w, err)
}

func integrationIDs(r *http.Request) (uuid.UUID, uuid.UUID, error) {
	org, ok := middleware.OrganizationIDFromContext(r.Context())
	if !ok {
		return uuid.Nil, uuid.Nil, apperror.NewBadRequest("organization context required")
	}
	id, err := uuid.Parse(chi.URLParam(r, "storage_integration_id"))
	if err != nil || id == uuid.Nil {
		return uuid.Nil, uuid.Nil, apperror.NewBadRequest("invalid storage integration ID")
	}
	return org, id, nil
}

func finishUpdate(w http.ResponseWriter, err error) {
	if err != nil {
		httputil.Error(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) SetRecordingPolicy(w http.ResponseWriter, r *http.Request) {
	org, id, err := integrationIDs(r)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	input, err := helper.DecodeJSON[struct {
		RecordCalls *bool `json:"record_calls"`
	}](r)
	if err != nil || input.RecordCalls == nil {
		httputil.Error(w, apperror.NewBadRequest("record_calls is required"))
		return
	}
	finishUpdate(w, h.service.SetRecordingPolicy(r.Context(), org, id, *input.RecordCalls))
}
