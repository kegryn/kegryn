package carriers

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/pgconv"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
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
	organizationID, err := middleware.RequireOrganizationID(r.Context())
	if err != nil {
		httputil.Error(w, err)
		return
	}
	req := httpapi.Decode[CreateCarrier](w, r, 1<<20)
	if req == nil {
		httputil.Error(w, apperror.NewBadRequest("invalid request body"))
		return
	}
	item, err := h.service.Create(r.Context(), organizationID, *req)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	httputil.Created(w, response(item))
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	organizationID, id, err := carrierIDs(r)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	item, err := h.service.Get(r.Context(), organizationID, id)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	httputil.OK(w, response(item))
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	organizationID, id, err := carrierIDs(r)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	req := httpapi.Decode[UpdateCarrier](w, r, 1<<20)
	if req == nil {
		httputil.Error(w, apperror.NewBadRequest("invalid request body"))
		return
	}
	item, err := h.service.Update(r.Context(), organizationID, id, *req)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	httputil.OK(w, response(item))
}

func carrierIDs(r *http.Request) (uuid.UUID, uuid.UUID, error) {
	organizationID, err := middleware.RequireOrganizationID(r.Context())
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	id, err := uuid.Parse(chi.URLParam(r, "carrier_id"))
	if err != nil || id == uuid.Nil {
		return uuid.Nil, uuid.Nil, apperror.NewBadRequest("invalid carrier_id")
	}
	return organizationID, id, nil
}

func response(item sqlc.Carrier) CarrierResponse {
	return CarrierResponse{
		ID:             item.ID,
		OrganizationID: item.OrganizationID,
		Name:           item.Name,
		CreatedAt:      pgconv.TimestamptzToTime(item.CreatedAt),
		UpdatedAt:      pgconv.TimestamptzToTime(item.UpdatedAt),
	}
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	organizationID, id, err := carrierIDs(r)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	if err := h.service.Delete(r.Context(), organizationID, id); err != nil {
		httputil.Error(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
