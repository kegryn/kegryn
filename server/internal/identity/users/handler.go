package users

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/kegryn/kegryn/server/internal/database/pgconv"
	"github.com/kegryn/kegryn/server/internal/identity/sessions"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
)

type Handler struct {
	Service Service
}

func (h *Handler) Profile(w http.ResponseWriter, r *http.Request) {
	current, err := sessions.FromRequest(r)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	input := &ProfileInput{}
	if r.Method == http.MethodPatch {
		input = httpapi.Decode[ProfileInput](w, r, 1024)
		if input == nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if input.Name == nil {
			w.WriteHeader(http.StatusUnprocessableEntity)
			return
		}
	}
	user, err := h.Service.Profile(r.Context(), current, *input)
	if errors.Is(err, ErrInvalidName) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	}
	if err != nil {
		w.WriteHeader(sessions.FailureStatus(err))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(UserProfile{
		ID:              user.ID.String(),
		Email:           user.Email,
		Name:            user.Name,
		EmailVerifiedAt: pgconv.TimestamptzToTimePtr(user.EmailVerifiedAt),
		DisabledAt:      pgconv.TimestamptzToTimePtr(user.DisabledAt),
		DeletedAt:       pgconv.TimestamptzToTimePtr(user.DeletedAt),
		AuthValidAfter:  pgconv.TimestamptzToTimePtr(user.AuthValidAfter),
		CreatedAt:       user.CreatedAt.Time,
		UpdatedAt:       user.UpdatedAt.Time,
	})
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	current, err := sessions.FromRequest(r)
	if err == nil {
		err = h.Service.Delete(r.Context(), current)
	}
	writeAccountResult(w, err, true)
}

func (h *Handler) ChangeEmail(w http.ResponseWriter, r *http.Request) {
	input := httpapi.Decode[EmailInput](w, r, 1024)
	if input == nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	current, err := sessions.FromRequest(r)
	if err == nil {
		err = h.Service.ChangeEmail(r.Context(), current, input.Email, false)
	}
	writeAccountResult(w, err, false)
}

func (h *Handler) ResendEmail(w http.ResponseWriter, r *http.Request) {
	current, err := sessions.FromRequest(r)
	if err == nil {
		err = h.Service.ChangeEmail(r.Context(), current, "", true)
	}
	writeAccountResult(w, err, false)
}

func (h *Handler) VerifyEmail(w http.ResponseWriter, r *http.Request) {
	input := httpapi.Decode[VerificationInput](w, r, 1024)
	if input == nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	current, err := sessions.FromRequest(r)
	if err == nil {
		err = h.Service.VerifyEmail(r.Context(), current, input.Code)
	}
	writeAccountResult(w, err, true)
}

func writeAccountResult(w http.ResponseWriter, err error, logout bool) {
	w.Header().Set("Cache-Control", "no-store")
	switch {
	case err == nil:
		if logout {
			sessions.SetCookie(w, sessions.Cookie, "", -time.Second)
		}
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, ErrInvalidEmail):
		w.WriteHeader(http.StatusUnprocessableEntity)
	case errors.Is(err, ErrLimited):
		w.WriteHeader(http.StatusTooManyRequests)
	case errors.Is(err, ErrRecentProof):
		w.WriteHeader(http.StatusForbidden)
	case errors.Is(err, ErrCode):
		w.WriteHeader(http.StatusUnauthorized)
	case errors.Is(err, ErrOwner), errors.Is(err, ErrChange), errors.Is(err, ErrAlreadyRegistered):
		w.WriteHeader(http.StatusConflict)
	default:
		w.WriteHeader(sessions.FailureStatus(err))
	}
}
