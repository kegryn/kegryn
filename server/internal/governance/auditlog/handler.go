package auditlog

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/kegryn/kegryn/server/internal/platform/middleware"
	"github.com/kegryn/kegryn/server/pkg/apperror"
	"github.com/kegryn/kegryn/server/pkg/httputil"
	"github.com/kegryn/kegryn/server/pkg/listquery"
)

type Handler struct{ service *Service }

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	h.read(w, r, false)
}

func (h *Handler) Export(w http.ResponseWriter, r *http.Request) {
	h.read(w, r, true)
}

func (h *Handler) read(w http.ResponseWriter, r *http.Request, export bool) {
	organizationID, ok := middleware.OrganizationIDFromContext(r.Context())
	if !ok {
		httputil.Error(w, apperror.NewBadRequest("organization context required"))
		return
	}
	req, filterErr := parseFilters(r)
	if filterErr != nil {
		httputil.Error(w, filterErr)
		return
	}
	limit, offset := int32(50), int32(0)
	if raw := r.URL.Query().Get("limit"); raw != "" {
		value, err := strconv.ParseInt(raw, 10, 32)
		if err != nil {
			httputil.Error(w, apperror.NewBadRequest("invalid limit"))
			return
		}
		limit = int32(value)
	}
	if raw := r.URL.Query().Get("offset"); raw != "" {
		value, err := strconv.ParseInt(raw, 10, 32)
		if err != nil {
			httputil.Error(w, apperror.NewBadRequest("invalid offset"))
			return
		}
		offset = int32(value)
	}
	req.Offset, req.Limit = offset, limit
	read := h.service.List
	if export {
		read = h.service.Export
	}
	items, err := read(r.Context(), organizationID, req)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	if export {
		w.Header().Set("Content-Type", "application/x-ndjson")
		w.Header().Set("Content-Disposition", `attachment; filename="audit-events.ndjson"`)
		w.Header().Set("Cache-Control", "no-store")
		enc := json.NewEncoder(w)
		for _, item := range items {
			if err := enc.Encode(item); err != nil {
				return
			}
		}
		return
	}
	httputil.OK(w, map[string]any{"audit_events": items})
}

func parseFilters(r *http.Request) (ListRequest, error) {
	p := listquery.Parser{Values: r.URL.Query()}
	req := ListRequest{
		Action:         p.Text("action"),
		ActorType:      p.Text("actor_type"),
		ActorID:        p.UUID("actor_id"),
		TargetType:     p.Text("target_type"),
		TargetID:       p.UUID("target_id"),
		OccurredFrom:   p.Time("occurred_from"),
		OccurredBefore: p.Time("occurred_before"),
	}
	return req, p.Err
}
