package calls

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
	"github.com/kegryn/kegryn/server/internal/platform/middleware"
	"github.com/kegryn/kegryn/server/pkg/apperror"
	"github.com/kegryn/kegryn/server/pkg/httputil"
	"github.com/kegryn/kegryn/server/pkg/listquery"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	organizationID, err := requestOrganizationID(r)
	if err != nil {
		httputil.Error(w, err)
		return
	}

	req := httpapi.Decode[CreateCall](w, r, 1<<20)
	if req == nil {
		httputil.Error(w, apperror.NewBadRequest("invalid request body"))
		return
	}

	call, err := h.service.Create(r.Context(), organizationID, *req)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	httputil.Created(w, callResponse(call))
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	organizationID, err := requestOrganizationID(r)
	if err != nil {
		httputil.Error(w, err)
		return
	}

	req, err := parseFilters(r)
	if err != nil {
		httputil.Error(w, err)
		return
	}

	items, err := h.service.List(r.Context(), organizationID, req)
	if err != nil {
		httputil.Error(w, err)
		return
	}

	response := make([]CallResponse, 0, len(items))
	for _, call := range items {
		response = append(response, callResponse(call))
	}
	httputil.JSON(w, http.StatusOK, listquery.Collection(response, req.Limit, req.Offset))
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	organizationID, id, err := requestCallIDs(r)
	if err != nil {
		httputil.Error(w, err)
		return
	}

	call, err := h.service.Get(r.Context(), organizationID, id)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	httputil.OK(w, callResponse(call))
}

func (h *Handler) Hangup(w http.ResponseWriter, r *http.Request) {
	organizationID, id, err := requestCallIDs(r)
	if err != nil {
		httputil.Error(w, err)
		return
	}

	if err := h.service.Hangup(r.Context(), organizationID, id); err != nil {
		httputil.Error(w, err)
		return
	}

	httputil.OK(w, HangupResult{Message: "call hangup action completed"})
}

func requestOrganizationID(r *http.Request) (uuid.UUID, error) {
	organizationID, ok := middleware.OrganizationIDFromContext(r.Context())
	if !ok {
		return uuid.Nil, apperror.NewBadRequest("organization context required")
	}
	return organizationID, nil
}

func requestCallIDs(r *http.Request) (uuid.UUID, uuid.UUID, error) {
	organizationID, err := requestOrganizationID(r)
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return uuid.Nil, uuid.Nil, apperror.NewBadRequest("invalid call id")
	}
	return organizationID, id, nil
}
