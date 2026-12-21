package retention

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
	"github.com/kegryn/kegryn/server/internal/platform/middleware"
	"github.com/kegryn/kegryn/server/pkg/apperror"
	"github.com/kegryn/kegryn/server/pkg/httputil"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{
		service: service,
	}
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	id, err := middleware.RequireOrganizationID(r.Context())
	if err != nil {
		httputil.Error(w, err)
		return
	}
	values, err := h.service.List(r.Context(), id)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	httputil.OK(w, RetentionList{Policies: values})
}

func (h *Handler) Upsert(w http.ResponseWriter, r *http.Request) {
	id, err := middleware.RequireOrganizationID(r.Context())
	if err != nil {
		httputil.Error(w, err)
		return
	}
	req := httpapi.Decode[UpsertRequest](w, r, 1<<20)
	if req == nil {
		httputil.Error(w, apperror.NewBadRequest("invalid request body"))
		return
	}
	value, err := h.service.Upsert(r.Context(), id, chi.URLParam(r, "resource"), *req)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	httputil.OK(w, value)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := middleware.RequireOrganizationID(r.Context())
	if err != nil {
		httputil.Error(w, err)
		return
	}
	if err := h.service.Delete(r.Context(), id, chi.URLParam(r, "resource")); err != nil {
		httputil.Error(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
