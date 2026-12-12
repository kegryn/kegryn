package providers

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/platform/middleware"
	"github.com/kegryn/kegryn/server/pkg/apperror"
	"github.com/kegryn/kegryn/server/pkg/httputil"
)

type Handler struct {
	service *Service
}

func (h Handler) Catalog(w http.ResponseWriter, r *http.Request) {
	httputil.OK(w, catalog)
}

func organization(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	org, ok := middleware.OrganizationIDFromContext(r.Context())
	if !ok {
		httputil.Error(w, apperror.NewForbidden("organization required"))
	}
	return org, ok
}

func (h Handler) Create(w http.ResponseWriter, r *http.Request) {
	org, ok := organization(w, r)
	if !ok {
		return
	}

	var req CredentialRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&req) != nil || decoder.Decode(new(any)) != io.EOF {
		httputil.Error(w, apperror.NewBadRequest("invalid credential request"))
		return
	}

	row, err := h.service.CreateCredential(r.Context(), org, req)
	if err != nil {
		httputil.Error(w, err)
		return
	}

	httputil.Created(w, row)
}

func (h Handler) List(w http.ResponseWriter, r *http.Request) {
	org, ok := organization(w, r)
	if !ok {
		return
	}

	rows, err := h.service.List(r.Context(), org)
	if err != nil {
		httputil.Error(w, err)
		return
	}

	httputil.OK(w, rows)
}

func (h Handler) Revoke(w http.ResponseWriter, r *http.Request) {
	org, ok := organization(w, r)
	if !ok {
		return
	}

	id, err := uuid.Parse(chi.URLParam(r, "credential_id"))
	if err != nil {
		httputil.Error(w, apperror.NewBadRequest("invalid credential id"))
		return
	}
	if err := h.service.Revoke(r.Context(), org, id); err != nil {
		httputil.Error(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
