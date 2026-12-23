package sessions

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/security/authn"
	"github.com/kegryn/kegryn/server/pkg/httputil"
	"github.com/kegryn/kegryn/server/pkg/listquery"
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
	req, err := parseFilters(r.URL.Query())
	if err != nil {
		httputil.Error(w, err)
		return
	}
	rows, err := h.Service.List(r.Context(), current, req)
	if err != nil {
		w.WriteHeader(FailureStatus(err))
		return
	}
	page := listquery.Collection(rows, req.Limit, req.Offset)
	data := make([]Session, len(page.Data))
	for i, row := range page.Data {
		data[i] = sessionView(sqlc.ResolveUserSessionRow(row))
	}
	httputil.JSON(w, http.StatusOK, SessionPage{Success: true, Data: data, Pagination: page.Pagination})
}

func (h *Handler) Current(w http.ResponseWriter, r *http.Request) {
	current, err := FromRequest(r)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	row, err := h.Service.Current(r.Context(), current)
	if err != nil {
		w.WriteHeader(FailureStatus(err))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(sessionView(row))
}

func sessionView(row sqlc.ResolveUserSessionRow) Session {
	var ip *string
	if row.IpAddress != nil {
		ip = new(row.IpAddress.String())
	}
	return Session{
		ID:                   row.ID.String(),
		UserID:               row.UserID.String(),
		AuthenticationMethod: row.AuthenticationMethod,
		IPAddress:            ip,
		UserAgent:            row.UserAgent,
		AuthenticatedAt:      row.AuthenticatedAt.Time,
		LastSeenAt:           row.LastSeenAt.Time,
		ExpiresAt:            row.ExpiresAt.Time,
		CreatedAt:            row.CreatedAt.Time,
	}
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
		w.WriteHeader(FailureStatus(err))
		return
	}
	if action == "logout-all" || target == current.SessionID {
		SetCookie(w, Cookie, "", -time.Second)
	}
	w.WriteHeader(http.StatusNoContent)
}

// FailureStatus covers session revalidation after acquiring the user lock.
func FailureStatus(err error) int {
	if errors.Is(err, ErrInvalidSession) || errors.Is(err, pgx.ErrNoRows) {
		return http.StatusUnauthorized
	}
	return http.StatusInternalServerError
}
