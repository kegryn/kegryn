package tools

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

func (h Handler) permissions(w http.ResponseWriter, r *http.Request) {
	org, ok := middleware.OrganizationIDFromContext(r.Context())
	if !ok || org == uuid.Nil {
		httputil.Error(w, apperror.NewForbidden("organization required"))
		return
	}

	agent, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil || agent == uuid.Nil {
		httputil.Error(w, apperror.NewBadRequest("invalid agent id"))
		return
	}

	if r.Method == http.MethodGet {
		rows, err := h.service.List(r.Context(), org, agent)
		if err != nil {
			httputil.Error(w, err)
			return
		}
		httputil.OK(w, rows)
		return
	}

	var req SetPermissionRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&req) != nil || decoder.Decode(new(any)) != io.EOF {
		httputil.Error(w, apperror.NewBadRequest("invalid tool permission"))
		return
	}

	if err := h.service.Set(r.Context(), org, agent, chi.URLParam(r, "name"), req); err != nil {
		httputil.Error(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
