package auditlog

import (
	"encoding/json"
	"net/http"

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
		for _, item := range items[:min(len(items), int(req.Limit))] {
			if err := enc.Encode(item); err != nil {
				return
			}
		}
		return
	}
	httputil.JSON(w, http.StatusOK, listquery.Collection(items, req.Limit, req.Offset))
}
