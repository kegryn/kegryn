package sessions

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/security/authn"
)

type Handler struct {
	Service Service
}

func FromRequest(r *http.Request) (Current, error) {
	principal, ok := authn.PrincipalFromContext(r.Context())
	cookie, err := r.Cookie(Cookie)
	if !ok || err != nil || principal.Credential.Type != authn.CredentialSession {
		return Current{}, ErrInvalidSession
	}
	return Current{
		UserID:    principal.Subject.ID,
		SessionID: principal.Credential.ID,
		Token:     cookie.Value,
	}, nil
}

func SetCookie(w http.ResponseWriter, name, value string, ttl time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(ttl.Seconds()),
	})
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	current, err := FromRequest(r)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	rows, err := h.Service.List(r.Context(), current)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(rows)
}

func (h *Handler) Current(w http.ResponseWriter, r *http.Request) {
	current, err := FromRequest(r)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	row, err := h.Service.Current(r.Context(), current)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(row)
}

func (h *Handler) Revoke(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil || id == uuid.Nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	h.revoke(w, r, id, "revoke")
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	h.revoke(w, r, uuid.Nil, "logout")
}

func (h *Handler) LogoutAll(w http.ResponseWriter, r *http.Request) {
	h.revoke(w, r, uuid.Nil, "logout-all")
}

func (h *Handler) revoke(w http.ResponseWriter, r *http.Request, target uuid.UUID, action string) {
	current, err := FromRequest(r)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if action == "logout" {
		target = current.SessionID
	}
	if err := h.Service.Revoke(r.Context(), current, target, action); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if action == "logout-all" || target == current.SessionID {
		SetCookie(w, Cookie, "", -time.Second)
	}
	w.WriteHeader(http.StatusNoContent)
}
