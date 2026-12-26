package knowledge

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
	return &Handler{service: service}
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	org, err := middleware.RequireOrganizationID(r.Context())
	if err != nil {
		httputil.Error(w, err)
		return
	}
	input := httpapi.Decode[CreateKnowledgeRequest](w, r, 16<<10)
	if input == nil {
		httputil.Error(w, apperror.NewBadRequest("invalid request body"))
		return
	}
	result, err := h.service.Create(r.Context(), org, *input)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	httputil.Created(w, result)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	org, err := middleware.RequireOrganizationID(r.Context())
	if err != nil {
		httputil.Error(w, err)
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "knowledge_id"))
	if err != nil || id == uuid.Nil {
		httputil.Error(w, apperror.NewBadRequest("invalid knowledge_id"))
		return
	}
	result, err := h.service.Get(r.Context(), org, id)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	httputil.OK(w, result)
}
