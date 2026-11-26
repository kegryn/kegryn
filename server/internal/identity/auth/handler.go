package auth

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/kegryn/kegryn/server/internal/identity/users"
)

// Handler serves authenticated application identity endpoints.
type Handler struct {
	users *users.Service
}

func NewHandler(userService *users.Service) *Handler {
	return &Handler{users: userService}
}

// Me returns the persisted Kegryn user for the authenticated Stytch identity.
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		writeUnauthenticated(w)
		return
	}

	user, err := h.users.GetByIdentity(r.Context(), principal.UserID)
	if err != nil {
		writeUserError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, user)
}

// Provision creates or updates the Kegryn user for the authenticated Stytch identity.
func (h *Handler) Provision(w http.ResponseWriter, r *http.Request) {
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		writeUnauthenticated(w)
		return
	}

	user, err := h.users.Provision(r.Context(), principal.UserID)
	if err != nil {
		writeUserError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func writeUserError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, users.ErrNotFound):
		writeError(w, http.StatusNotFound, "user_not_found")
	case errors.Is(err, users.ErrEmailConflict):
		writeError(w, http.StatusConflict, "email_conflict")
	case errors.Is(err, users.ErrInvalidProfile):
		writeError(w, http.StatusUnprocessableEntity, "invalid_identity_profile")
	case errors.Is(err, users.ErrIdentityProviderUnavailable):
		writeError(w, http.StatusBadGateway, "identity_provider_unavailable")
	default:
		writeError(w, http.StatusServiceUnavailable, "service_unavailable")
	}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]string{"code": code},
	})
}
