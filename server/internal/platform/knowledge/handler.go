package knowledge

import (
	"context"
	"errors"
	"io"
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
	org, id, ok := knowledgeIDs(w, r)
	if !ok {
		return
	}
	result, err := h.service.Get(r.Context(), org, id)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	httputil.OK(w, result)
}

const maxPDFSize = 10 << 20

func (h *Handler) UploadPDF(w http.ResponseWriter, r *http.Request) {
	org, knowledge, ok := knowledgeIDs(w, r)
	if !ok {
		return
	}
	if err := validatePDFContentType(r.Header.Get("Content-Type")); err != nil {
		httputil.Error(w, err)
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxPDFSize))
	var sizeErr *http.MaxBytesError
	if errors.As(err, &sizeErr) {
		httputil.Error(w, apperror.NewPayloadTooLarge("PDF must be 10 MiB or smaller"))
		return
	}
	if err != nil {
		httputil.Error(w, apperror.NewBadRequest("could not read PDF"))
		return
	}
	result, err := h.service.UploadPDF(r.Context(), org, knowledge, r.URL.Query().Get("name"), data)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	httputil.Created(w, result)
}

func (h *Handler) GetSource(w http.ResponseWriter, r *http.Request) {
	org, knowledge, ok := knowledgeIDs(w, r)
	if !ok {
		return
	}
	source, ok := routeID(w, r, "source_id")
	if !ok {
		return
	}
	result, err := h.service.GetSource(r.Context(), org, knowledge, source)
	if err != nil {
		httputil.Error(w, err)
		return
	}
	httputil.OK(w, result)
}

func (h *Handler) DeleteSource(w http.ResponseWriter, r *http.Request) {
	org, knowledge, ok := knowledgeIDs(w, r)
	if !ok {
		return
	}
	source, ok := routeID(w, r, "source_id")
	if !ok {
		return
	}
	if err := h.service.DeleteSource(r.Context(), org, knowledge, source); err != nil {
		httputil.Error(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Attach(w http.ResponseWriter, r *http.Request) {
	h.changeAttachment(w, r, h.service.Attach)
}

func (h *Handler) Detach(w http.ResponseWriter, r *http.Request) {
	h.changeAttachment(w, r, h.service.Detach)
}

func (h *Handler) changeAttachment(
	w http.ResponseWriter,
	r *http.Request,
	change func(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) error,
) {
	org, knowledge, ok := knowledgeIDs(w, r)
	if !ok {
		return
	}
	agent, ok := routeID(w, r, "agent_id")
	if !ok {
		return
	}
	if err := change(r.Context(), org, agent, knowledge); err != nil {
		httputil.Error(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func knowledgeIDs(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, bool) {
	org, err := middleware.RequireOrganizationID(r.Context())
	if err != nil {
		httputil.Error(w, err)
		return uuid.Nil, uuid.Nil, false
	}
	knowledge, ok := routeID(w, r, "knowledge_id")
	return org, knowledge, ok
}

func routeID(w http.ResponseWriter, r *http.Request, field string) (uuid.UUID, bool) {
	id, err := parseRouteID(chi.URLParam(r, field), field)
	if err != nil {
		httputil.Error(w, err)
		return uuid.Nil, false
	}
	return id, true
}
