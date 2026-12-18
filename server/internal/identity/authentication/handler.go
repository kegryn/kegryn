package authentication

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/identity/credentials"
	"github.com/kegryn/kegryn/server/internal/identity/recovery"
	"github.com/kegryn/kegryn/server/internal/identity/sessions"
	"github.com/kegryn/kegryn/server/internal/identity/users"
)

const flowCookie = "__Host-kegryn-flow"

type Handler struct {
	Service Service
	Origin  string
}

func (h *Handler) RequireOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if h.Origin == "" || (origin != h.Origin && (r.Method != http.MethodGet || origin != "")) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) Action(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		h.flow(w, r, action)
	}
}

func (h *Handler) flow(w http.ResponseWriter, r *http.Request, action string) {
	ctx := r.Context()
	w.Header().Set("Cache-Control", "no-store")
	var cmd *Command
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&cmd) != nil || cmd == nil || decoder.Decode(new(any)) != io.EOF {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if action != "start" && cmd.Version < 1 {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	cmd.Action = action
	cmd.device = deviceName(r.UserAgent())
	if action == "method" && cmd.selectAction() != nil {
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	}
	var token string
	if cmd.Action == "start" {
		token = sessions.Token()
	} else {
		cookie, err := r.Cookie(flowCookie)
		if err != nil || len(cookie.Value) != 64 {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		token = cookie.Value
	}
	out, err := h.Service.Execute(ctx, token, *cmd)
	if err == nil && out.State == "rejected" {
		err = ErrDenied
	}
	if err != nil {
		status := failureStatus(err)
		if errors.Is(err, ErrDelivery) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			json.NewEncoder(w).Encode(struct {
				Error string `json:"error"`
				Flow  Result `json:"flow"`
			}{"delivery_failed", out})
			return
		}
		w.WriteHeader(status)
		return
	}
	slog.InfoContext(ctx, "identity transition",
		"action", cmd.Action,
		"state", out.State,
		"flow", sessions.Digest(token)[:16],
	)
	if cmd.Action == "start" {
		sessions.SetCookie(w, flowCookie, token, TTL)
	}
	if out.Session != "" || out.State == StateCancelled {
		sessions.SetCookie(w, flowCookie, "", -time.Second)
	}
	if out.Session != "" {
		sessions.SetCookie(w, sessions.Cookie, out.Session, sessions.Lifetime)
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(out)
}

func (h *Handler) Current(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	cookie, err := r.Cookie(flowCookie)
	if err != nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if len(cookie.Value) != 64 {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	flow, err := h.Service.Current(r.Context(), cookie.Value)
	if errors.Is(err, pgx.ErrNoRows) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err != nil {
		w.WriteHeader(failureStatus(err))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(flow)
}

func failureStatus(err error) int {
	switch {
	case errors.Is(err, ErrDenied), errors.Is(err, credentials.ErrInvalidCredentials):
		return http.StatusUnauthorized
	case errors.Is(err, ErrConflict),
		errors.Is(err, users.ErrVerificationRequired),
		errors.Is(err, users.ErrAlreadyRegistered),
		errors.Is(err, recovery.ErrProofRequired):
		return http.StatusConflict
	case errors.Is(err, ErrExpired):
		return http.StatusGone
	case errors.Is(err, ErrInvalidMethod),
		errors.Is(err, users.ErrInvalidEmail),
		errors.Is(err, users.ErrInvalidName),
		errors.Is(err, credentials.ErrPasswordLength):
		return http.StatusUnprocessableEntity
	case errors.Is(err, ErrLimited):
		return http.StatusTooManyRequests
	default:
		return http.StatusInternalServerError
	}
}

// AuditFailures records matched routes only. A failed proof cannot establish
// an actor or organization, and request paths can contain private identifiers.
func (h *Handler) AuditFailures(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		response := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(response, r)
		if response.Status() < 400 {
			return
		}

		// Request middleware generates this ID server-side.
		attempt, err := uuid.Parse(w.Header().Get("X-Request-ID"))
		if err != nil {
			attempt = uuid.New()
		}
		route := chi.RouteContext(r.Context()).RoutePattern()
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 2*time.Second)
		defer cancel()
		err = h.Service.auditFailure(ctx, attempt, r.Method, route, response.Status())
		if err != nil {
			slog.ErrorContext(ctx, "identity audit unavailable", "attempt", attempt,
				"method", r.Method, "route", route, "status", response.Status())
		}
	})
}

// Never include raw, caller-controlled User-Agent strings in security mail.
func deviceName(agent string) string {
	for _, label := range []string{"iPhone", "iPad", "Android", "Windows", "Macintosh", "Linux"} {
		if strings.Contains(agent, label) {
			return label
		}
	}
	return "Unknown device"
}
