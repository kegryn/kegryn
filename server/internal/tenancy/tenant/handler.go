package tenant

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/identity/auth"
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
		writeTenantError(w, http.StatusUnauthorized, "unauthenticated")
		return
	}
	var input CreateInput
	if err := decodeTenantJSON(w, r, &input); err != nil {
		writeTenantError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	tenant, err := h.service.Create(r.Context(), principal, input)
	if err != nil {
		writeTenantServiceError(w, err)
		return
	}
	writeTenantJSON(w, http.StatusCreated, tenant)
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	principal, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		writeTenantError(w, http.StatusUnauthorized, "unauthenticated")
		return
	}
	tenants, err := h.service.List(r.Context(), principal)
	if err != nil {
		writeTenantServiceError(w, err)
		return
	}
	writeTenantJSON(w, http.StatusOK, tenants)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	principal, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		writeTenantError(w, http.StatusUnauthorized, "unauthenticated")
		return
	}
	id, ok := tenantID(w, r)
	if !ok {
		return
	}
	tenant, err := h.service.Get(r.Context(), principal, id)
	if err != nil {
		writeTenantServiceError(w, err)
		return
	}
	writeTenantJSON(w, http.StatusOK, tenant)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	principal, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		writeTenantError(w, http.StatusUnauthorized, "unauthenticated")
		return
	}
	id, ok := tenantID(w, r)
	if !ok {
		return
	}
	var input UpdateInput
	if err := decodeTenantJSON(w, r, &input); err != nil {
		writeTenantError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	tenant, err := h.service.Update(r.Context(), principal, id, input)
	if err != nil {
		writeTenantServiceError(w, err)
		return
	}
	writeTenantJSON(w, http.StatusOK, tenant)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	principal, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		writeTenantError(w, http.StatusUnauthorized, "unauthenticated")
		return
	}
	id, ok := tenantID(w, r)
	if !ok {
		return
	}
	if err := h.service.Disable(r.Context(), principal, id); err != nil {
		writeTenantServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func tenantID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "tenant_id"))
	if err != nil {
		writeTenantError(w, http.StatusBadRequest, "invalid_tenant_id")
		return uuid.Nil, false
	}
	return id, true
}

func decodeTenantJSON(w http.ResponseWriter, r *http.Request, value any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("tenant: request must contain one JSON value")
	}
	return nil
}

func writeTenantServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidInput), errors.Is(err, ErrNameRequired),
		errors.Is(err, ErrEmailRequired), errors.Is(err, ErrInvalidEmail),
		errors.Is(err, ErrInvalidName):
		writeTenantError(w, http.StatusBadRequest, "validation_error")
	case errors.Is(err, ErrUserNotProvisioned):
		writeTenantError(w, http.StatusConflict, "user_not_provisioned")
	case errors.Is(err, ErrNotFound):
		writeTenantError(w, http.StatusNotFound, "tenant_not_found")
	default:
		writeTenantError(w, http.StatusServiceUnavailable, "service_unavailable")
	}
}

func writeTenantJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeTenantError(w http.ResponseWriter, status int, code string) {
	writeTenantJSON(w, status, map[string]any{
		"error": map[string]string{"code": code},
	})
}
