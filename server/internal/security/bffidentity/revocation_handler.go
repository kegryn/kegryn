package bffidentity

import (
	"context"
	"net/http"
	"strings"
)

type SessionRevoker interface {
	Revoke(ctx context.Context, issuer, sessionID string) error
}

type RevocationHandler struct {
	verifier *RevocationVerifier
	revoker  SessionRevoker
}

func NewRevocationHandler(verifier *RevocationVerifier, revoker SessionRevoker) *RevocationHandler {
	return &RevocationHandler{
		verifier: verifier,
		revoker:  revoker,
	}
}

func (h *RevocationHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if h == nil || h.verifier == nil || h.revoker == nil {
		http.Error(w, "session revocation unavailable", http.StatusServiceUnavailable)
		return
	}

	scheme, token, ok := strings.Cut(strings.TrimSpace(r.Header.Get("Authorization")), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || strings.TrimSpace(token) == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	claims, err := h.verifier.Verify(strings.TrimSpace(token))
	if err != nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if err := h.revoker.Revoke(r.Context(), claims.Issuer, claims.SessionID); err != nil {
		http.Error(w, "session revocation unavailable", http.StatusServiceUnavailable)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
