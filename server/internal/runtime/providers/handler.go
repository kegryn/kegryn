package providers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/platform/middleware"
	"github.com/kegryn/kegryn/server/pkg/apperror"
	"github.com/kegryn/kegryn/server/pkg/httputil"
	"github.com/kegryn/kegryn/server/pkg/listquery"
)

type Handler struct {
	service *Service
}

func (h Handler) Catalog(w http.ResponseWriter, r *http.Request) {
	req, err := parseCatalogFilters(r.URL.Query())
	if err != nil {
		httputil.Error(w, err)
		return
	}
	catalog, err := h.service.Catalog(r.Context(), req)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	httputil.JSON(w, http.StatusOK, listquery.Collection(catalog, req.Limit, req.Offset))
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

	req, err := parseFilters(r.URL.Query())
	if err != nil {
		httputil.Error(w, err)
		return
	}
	rows, err := h.service.List(r.Context(), org, req)
	if err != nil {
		httputil.Error(w, err)
		return
	}

	httputil.JSON(w, http.StatusOK, listquery.Collection(rows, req.Limit, req.Offset))
}

func (h Handler) Revoke(w http.ResponseWriter, r *http.Request) {
	h.credentialAction(w, r, h.service.Revoke)
}

func (h Handler) Verify(w http.ResponseWriter, r *http.Request) {
	h.credentialAction(w, r, h.service.Verify)
}

func (h Handler) credentialAction(
	w http.ResponseWriter,
	r *http.Request,
	action func(context.Context, uuid.UUID, uuid.UUID) error,
) {
	org, ok := organization(w, r)
	if !ok {
		return
	}

	id, err := uuid.Parse(chi.URLParam(r, "credential_id"))
	if err != nil || id == uuid.Nil {
		httputil.Error(w, apperror.NewBadRequest("invalid credential id"))
		return
	}
	if err := action(r.Context(), org, id); err != nil {
		httputil.Error(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h Handler) Rotate(w http.ResponseWriter, r *http.Request) {
	h.credentialAction(w, r, func(ctx context.Context, org, id uuid.UUID) error {
		var req RotationRequest
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&req) != nil || decoder.Decode(new(any)) != io.EOF {
			return apperror.NewBadRequest("invalid rotation request")
		}
		return h.service.Rotate(ctx, org, id, req.Key)
	})
}
