package auth

import (
	"net/http"

	"github.com/kegryn/kegryn/server/pkg/response"
)

// Handler serves authenticated identity endpoints.
type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		writeUnauthenticated(w)
		return
	}

	result, err := h.service.Me(r.Context(), principal)
	if err != nil {
		response.ErrorCode(w, http.StatusServiceUnavailable, "service_unavailable")
		return
	}

	response.JSON(w, http.StatusOK, result)
}

func (h *Handler) Provision(w http.ResponseWriter, r *http.Request) {
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		writeUnauthenticated(w)
		return
	}

	result, err := h.service.Provision(r.Context(), principal)
	if err != nil {
		response.ErrorCode(w, http.StatusServiceUnavailable, "service_unavailable")
		return
	}

	response.JSON(w, http.StatusOK, result)
}

func writeUnauthenticated(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	response.ErrorCode(w, http.StatusUnauthorized, "unauthenticated")
}
