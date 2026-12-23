package networking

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

func NewHandler(service *Service) *Handler {
	return &Handler{
		service: service,
	}
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	organizationID, err := middleware.RequireOrganizationID(r.Context())
	if err != nil {
		httputil.Error(w, err)
		return
	}
	req := httpapi.Decode[CreateRequest](w, r, 4096)
	if req == nil {
		httputil.Error(w, apperror.NewBadRequest("invalid request body"))
		return
	}
	value, err := h.service.Create(r.Context(), organizationID, *req)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	httputil.Created(w, value)
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	organizationID, err := middleware.RequireOrganizationID(r.Context())
	if err != nil {
		httputil.Error(w, err)
		return
	}
	values, err := h.service.List(r.Context(), organizationID)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	httputil.OK(w, NetworkPolicyList{Policies: values})
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	organizationID, err := middleware.RequireOrganizationID(r.Context())
	if err != nil {
		httputil.Error(w, err)
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "network_policy_id"))
	if err != nil {
		httputil.Error(w, apperror.NewBadRequest("invalid network_policy_id"))
		return
	}
	if err := h.service.Delete(r.Context(), organizationID, id); err != nil {
		httputil.Error(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	organizationID, err := middleware.RequireOrganizationID(r.Context())
	if err != nil {
		httputil.Error(w, err)
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "network_policy_id"))
	if err != nil {
		httputil.Error(w, apperror.NewBadRequest("invalid network_policy_id"))
		return
	}
	req := httpapi.Decode[UpdateRequest](w, r, 4096)
	if req == nil {
		httputil.Error(w, apperror.NewBadRequest("invalid request body"))
		return
	}
	value, err := h.service.Update(r.Context(), organizationID, id, *req)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	httputil.OK(w, value)
}
