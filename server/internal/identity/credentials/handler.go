package credentials

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/kegryn/kegryn/server/internal/identity/sessions"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
)

type Handler struct {
	Service Service
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	current, err := sessions.FromRequest(r)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	methods, err := h.Service.List(r.Context(), current)
	if err != nil {
		w.WriteHeader(sessions.FailureStatus(err))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(methods)
}

func (h *Handler) SetPassword(w http.ResponseWriter, r *http.Request) {
	current, err := sessions.FromRequest(r)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	create := r.Method == http.MethodPost
	var input *PasswordInput
	if create {
		if body := httpapi.Decode[CreatePassword](w, r, 4096); body != nil {
			input = &PasswordInput{Password: body.Password}
		}
	} else {
		input = httpapi.Decode[PasswordInput](w, r, 4096)
	}
	if input == nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	token, err := h.Service.SetPassword(r.Context(), current, *input, create)
	switch {
	case errors.Is(err, ErrPasswordLength):
		w.WriteHeader(http.StatusUnprocessableEntity)
	case errors.Is(err, ErrLimited):
		w.WriteHeader(http.StatusTooManyRequests)
	case errors.Is(err, ErrConflict):
		w.WriteHeader(http.StatusConflict)
	case errors.Is(err, ErrInvalidCredentials):
		w.WriteHeader(http.StatusUnauthorized)
	case errors.Is(err, ErrRecentProofRequired):
		w.WriteHeader(http.StatusForbidden)
	case err != nil:
		w.WriteHeader(sessions.FailureStatus(err))
	default:
		sessions.SetCookie(w, sessions.Cookie, token, sessions.Lifetime)
		w.WriteHeader(http.StatusNoContent)
	}
}
