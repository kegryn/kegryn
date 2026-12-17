package authentication

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/kegryn/kegryn/server/internal/identity/sessions"
)

const flowCookie = "__Host-kegryn-flow"

type Handler struct {
	Service Service
	Origin  string
}

func (h *Handler) RequireOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != h.Origin || h.Origin == "" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) Flow(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	w.Header().Set("Cache-Control", "no-store")
	var cmd Command
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&cmd) != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	token := sessions.Token()
	if cmd.Action != "start" {
		cookie, err := r.Cookie(flowCookie)
		if err != nil || len(cookie.Value) != 64 {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		token = cookie.Value
	}
	out, err := h.Service.Execute(ctx, token, cmd)
	if errors.Is(err, ErrDelivery) {
		slog.ErrorContext(ctx, "verification delivery failed")
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	if err != nil || out.State == "rejected" {
		slog.WarnContext(ctx, "identity request rejected", "flow", sessions.Digest(token)[:16])
		if errors.Is(err, ErrLimited) {
			w.WriteHeader(http.StatusTooManyRequests)
		} else {
			w.WriteHeader(http.StatusUnauthorized)
		}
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
