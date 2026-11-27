package tenant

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

	input, err := httpx.DecodeJSON[CreateInput](r)
	if err != nil {
		writeRequestError(w, err)
		return
	}

	tenant, err := h.service.Create(r.Context(), principal, input)
	if err != nil {
		writeTenantServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusCreated, tenant)
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	principal, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		response.ErrorCode(w, http.StatusUnauthorized, "unauthenticated")
		return
	}

	tenants, err := h.service.List(r.Context(), principal)
	if err != nil {
		writeTenantServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, tenants)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	principal, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		response.ErrorCode(w, http.StatusUnauthorized, "unauthenticated")
		return
	}

	id, ok := parseTenantID(r)
	if !ok {
		response.ErrorCode(w, http.StatusBadRequest, "invalid_tenant_id")
		return
	}

	tenant, err := h.service.Get(r.Context(), principal, id)
	if err != nil {
		writeTenantServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, tenant)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	principal, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		response.ErrorCode(w, http.StatusUnauthorized, "unauthenticated")
		return
	}

	id, ok := parseTenantID(r)
	if !ok {
		response.ErrorCode(w, http.StatusBadRequest, "invalid_tenant_id")
		return
	}

	input, err := httpx.DecodeJSON[UpdateInput](r)
	if err != nil {
		writeRequestError(w, err)
		return
	}

	tenant, err := h.service.Update(r.Context(), principal, id, input)
	if err != nil {
		writeTenantServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, tenant)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	principal, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		response.ErrorCode(w, http.StatusUnauthorized, "unauthenticated")
		return
	}

	id, ok := parseTenantID(r)
	if !ok {
		response.ErrorCode(w, http.StatusBadRequest, "invalid_tenant_id")
		return
	}

	if err := h.service.Disable(r.Context(), principal, id); err != nil {
		writeTenantServiceError(w, err)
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

func writeTenantServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidInput),
		errors.Is(err, ErrNameRequired),
		errors.Is(err, ErrEmailRequired),
		errors.Is(err, ErrInvalidEmail),
		errors.Is(err, ErrInvalidName):
		response.ErrorCode(w, http.StatusBadRequest, "validation_error")
	case errors.Is(err, ErrUserNotProvisioned):
		response.ErrorCode(w, http.StatusConflict, "user_not_provisioned")
	case errors.Is(err, ErrNotFound):
		response.ErrorCode(w, http.StatusNotFound, "tenant_not_found")
	default:
		response.ErrorCode(w, http.StatusServiceUnavailable, "service_unavailable")
	}
}
