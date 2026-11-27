package members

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

	result, err := h.service.List(r.Context(), principal, tenantID)
	if err != nil {
		writeServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, result)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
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

	userID, ok := parseUserID(r)
	if !ok {
		response.ErrorCode(w, http.StatusBadRequest, "invalid_user_id")
		return
	}

	result, err := h.service.Get(r.Context(), principal, tenantID, userID)
	if err != nil {
		writeServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, result)
}

func (h *Handler) UpdateRole(w http.ResponseWriter, r *http.Request) {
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

	userID, ok := parseUserID(r)
	if !ok {
		response.ErrorCode(w, http.StatusBadRequest, "invalid_user_id")
		return
	}

	input, err := httpx.DecodeJSON[UpdateRoleInput](r)
	if err != nil {
		writeRequestError(w, err)
		return
	}

	result, err := h.service.UpdateRole(r.Context(), principal, tenantID, userID, input)
	if err != nil {
		writeServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, result)
}

func (h *Handler) Remove(w http.ResponseWriter, r *http.Request) {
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

	userID, ok := parseUserID(r)
	if !ok {
		response.ErrorCode(w, http.StatusBadRequest, "invalid_user_id")
		return
	}

	if err := h.service.Remove(r.Context(), principal, tenantID, userID); err != nil {
		writeServiceError(w, err)
		return
	}

	response.NoContent(w)
}

func parseTenantID(r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "tenant_id"))
	return id, err == nil
}

func parseUserID(r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "user_id"))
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
	case errors.Is(err, ErrInvalidInput), errors.Is(err, ErrInvalidRole):
		response.ErrorCode(w, http.StatusBadRequest, "validation_error")
	case errors.Is(err, ErrNotFound):
		response.ErrorCode(w, http.StatusNotFound, "member_not_found")
	default:
		response.ErrorCode(w, http.StatusServiceUnavailable, "service_unavailable")
	}
}
