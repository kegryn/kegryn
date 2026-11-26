package auth

import (
	"encoding/json"
	"net/http"
)

// Handler serves the authentication HTTP endpoints.
type Handler struct{}

// NewHandler creates an authentication handler.
func NewHandler() *Handler {
	return &Handler{}
}

// Me returns the identity associated with the authenticated request.
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		writeUnauthenticated(w)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(principal); err != nil {
		// The response may already be partially written; there is no useful
		// recovery response to send at this point.
		return
	}
}
