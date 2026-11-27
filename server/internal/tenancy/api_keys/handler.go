package api_keys

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/identity/auth"
	"github.com/kegryn/kegryn/server/pkg/httpx"
	"github.com/kegryn/kegryn/server/pkg/response"
	"github.com/kegryn/kegryn/server/pkg/uuid"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	principal, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		response.ErrorCode(w, http.StatusUnauthorized, "unauthenticated")
		return
	}

	tenantID, ok := parseTenantID(r)
	if !ok {
		response.ErrorCode(w, http.StatusBadRequest, "invalid_tenant_id")
		return
	}

	input, err := httpx.DecodeJSON[CreateInput](r)
	if err != nil {
		writeRequestError(w, err)
		return
	}

	result, err := h.service.Create(r.Context(), principal, tenantID, input)
	if err != nil {
		writeServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusCreated, result)
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	principal, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		response.ErrorCode(w, http.StatusUnauthorized, "unauthenticated")
		return
	}

	tenantID, ok := parseTenantID(r)
	if !ok {
		response.ErrorCode(w, http.StatusBadRequest, "invalid_tenant_id")
		return
	}

	keys, err := h.service.List(r.Context(), principal, tenantID)
	if err != nil {
		writeServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, keys)
}

func (h *Handler) Revoke(w http.ResponseWriter, r *http.Request) {
	principal, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		response.ErrorCode(w, http.StatusUnauthorized, "unauthenticated")
		return
	}

	tenantID, ok := parseTenantID(r)
	if !ok {
		response.ErrorCode(w, http.StatusBadRequest, "invalid_tenant_id")
		return
	}

	id, err := uuid.Parse(chi.URLParam(r, "key_id"))
	if err != nil {
		response.ErrorCode(w, http.StatusBadRequest, "invalid_api_key_id")
		return
	}

	if err := h.service.Revoke(r.Context(), principal, tenantID, id); err != nil {
		writeServiceError(w, err)
		return
	}

	response.NoContent(w)
}

func parseTenantID(r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "tenant_id"))
	return id, err == nil
}

func writeRequestError(w http.ResponseWriter, err error) {
	if errors.Is(err, httpx.ErrBodyTooLarge) {
		response.ErrorCode(w, http.StatusRequestEntityTooLarge, "request_body_too_large")
		return
	}

	response.ErrorCode(w, http.StatusBadRequest, "invalid_request")
}

func writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidInput),
		errors.Is(err, ErrInvalidName),
		errors.Is(err, ErrInvalidExpiry):
		response.ErrorCode(w, http.StatusBadRequest, "validation_error")
	case errors.Is(err, ErrNotFound):
		response.ErrorCode(w, http.StatusNotFound, "api_key_not_found")
	default:
		response.ErrorCode(w, http.StatusServiceUnavailable, "service_unavailable")
	}
}
