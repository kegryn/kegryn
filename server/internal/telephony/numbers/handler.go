package numbers

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/platform/middleware"
	"github.com/kegryn/kegryn/server/pkg/apperror"
	"github.com/kegryn/kegryn/server/pkg/helper"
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
	req, err := helper.DecodeJSON[CreateRequest](r)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	number, err := h.service.Create(r.Context(), organizationID, req)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	httputil.Created(w, response(number))
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	organizationID, err := requestOrganizationID(r)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	req, filterErr := parseFilters(r)
	if filterErr != nil {
		httputil.Error(w, filterErr)
		return
	}
	rows, err := h.service.List(r.Context(), organizationID, req)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	items := make([]Response, 0, len(rows))
	for _, number := range rows {
		items = append(items, response(number))
	}
	httputil.OK(w, map[string]any{"numbers": items})
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	organizationID, numberID, err := requestIDs(r)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	number, err := h.service.Get(r.Context(), organizationID, numberID)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	httputil.OK(w, response(number))
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	organizationID, numberID, err := requestIDs(r)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	req, err := helper.DecodeJSON[UpdateRequest](r)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	number, err := h.service.Update(r.Context(), organizationID, numberID, req)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	httputil.OK(w, response(number))
}

func (h *Handler) SetTrunk(w http.ResponseWriter, r *http.Request) {
	organizationID, numberID, err := requestIDs(r)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	req, err := helper.DecodeJSON[SetTrunkRequest](r)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	number, err := h.service.SetTrunk(r.Context(), organizationID, numberID, req)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	httputil.OK(w, response(number))
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	organizationID, numberID, err := requestIDs(r)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	if err := h.service.Delete(r.Context(), organizationID, numberID); err != nil {
		httputil.Error(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func requestOrganizationID(r *http.Request) (uuid.UUID, error) {
	id, ok := middleware.OrganizationIDFromContext(r.Context())
	if !ok || id == uuid.Nil {
		return uuid.Nil, apperror.NewBadRequest("organization context required")
	}
	return id, nil
}

func requestIDs(r *http.Request) (uuid.UUID, uuid.UUID, error) {
	organizationID, err := requestOrganizationID(r)
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	id, err := uuid.Parse(chi.URLParam(r, "number_id"))
	if err != nil || id == uuid.Nil {
		return uuid.Nil, uuid.Nil, apperror.NewBadRequest("invalid number id")
	}
	return organizationID, id, nil
}

func parseFilters(r *http.Request) (ListRequest, error) {
	p := listquery.Parser{Values: r.URL.Query()}
	req := ListRequest{
		Status:       p.Text("status"),
		CountryCode:  p.Text("country_code"),
		TrunkID:      p.UUID("trunk_id"),
		VoiceEnabled: p.Bool("voice_enabled"),
	}
	if req.CountryCode != nil {
		value := strings.ToUpper(*req.CountryCode)
		req.CountryCode = &value
	}
	return req, p.Err
}

func (h *Handler) GetAgent(w http.ResponseWriter, r *http.Request) {
	org, id, err := requestIDs(r)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	row, err := h.service.GetAgent(r.Context(), org, id)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	httputil.OK(w, row)
}

func (h *Handler) SetAgent(w http.ResponseWriter, r *http.Request) {
	org, id, err := requestIDs(r)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	req, err := helper.DecodeJSON[SetAgentRequest](r)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	row, err := h.service.SetAgent(r.Context(), org, id, req)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	httputil.OK(w, row)
}

func (h *Handler) RemoveAgent(w http.ResponseWriter, r *http.Request) {
	org, id, err := requestIDs(r)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	if err := h.service.RemoveAgent(r.Context(), org, id); err != nil {
		httputil.Error(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
