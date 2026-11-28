package invitations

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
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
	tenantID, ok := parseID(chi.URLParam(r, "tenant_id"))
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
	tenantID, ok := parseID(chi.URLParam(r, "tenant_id"))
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

func (h *Handler) Revoke(w http.ResponseWriter, r *http.Request) {
	principal, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		response.ErrorCode(w, http.StatusUnauthorized, "unauthenticated")
		return
	}
	tenantID, ok := parseID(chi.URLParam(r, "tenant_id"))
	if !ok {
		response.ErrorCode(w, http.StatusBadRequest, "invalid_tenant_id")
		return
	}
	invitationID, ok := parseID(chi.URLParam(r, "invitation_id"))
	if !ok {
		response.ErrorCode(w, http.StatusBadRequest, "invalid_invitation_id")
		return
	}

	if err := h.service.Revoke(r.Context(), principal, tenantID, invitationID); err != nil {
		writeServiceError(w, err)
		return
	}

	response.NoContent(w)
}

func (h *Handler) Accept(w http.ResponseWriter, r *http.Request) {
	principal, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		response.ErrorCode(w, http.StatusUnauthorized, "unauthenticated")
		return
	}
	input, err := httpx.DecodeJSON[AcceptInput](r)
	if err != nil {
		writeRequestError(w, err)
		return
	}

	result, err := h.service.Accept(r.Context(), principal, input)
	if err != nil {
		writeServiceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, result)
}

func parseID(value string) (uuid.UUID, bool) {
	id, err := uuid.Parse(value)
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
		errors.Is(err, ErrInvalidEmail),
		errors.Is(err, ErrInvalidRole):
		response.ErrorCode(w, http.StatusBadRequest, "validation_error")
	case errors.Is(err, ErrForbidden):
		response.ErrorCode(w, http.StatusForbidden, "forbidden")
	case errors.Is(err, ErrNotFound):
		response.ErrorCode(w, http.StatusNotFound, "invitation_not_found")
	case errors.Is(err, ErrAlreadyPending):
		response.ErrorCode(w, http.StatusConflict, "invitation_already_pending")
	case errors.Is(err, ErrAlreadyMember):
		response.ErrorCode(w, http.StatusConflict, "already_tenant_member")
	case errors.Is(err, ErrNotPending):
		response.ErrorCode(w, http.StatusConflict, "invitation_not_pending")
	case errors.Is(err, ErrExpired):
		response.ErrorCode(w, http.StatusGone, "invitation_expired")
	case errors.Is(err, ErrEmailMismatch):
		response.ErrorCode(w, http.StatusForbidden, "invitation_email_mismatch")
	default:
		response.ErrorCode(w, http.StatusServiceUnavailable, "service_unavailable")
	}
}
