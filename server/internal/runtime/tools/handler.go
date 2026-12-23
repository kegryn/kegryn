package tools

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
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

	req := httpapi.Decode[SetPermissionRequest](w, r, 1024)
	if req == nil {
		httputil.Error(w, apperror.NewBadRequest("invalid tool permission"))
		return
	}

	if err := h.service.Set(r.Context(), org, agent, chi.URLParam(r, "name"), *req); err != nil {
		httputil.Error(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
