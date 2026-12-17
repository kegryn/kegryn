package authentication

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/kegryn/kegryn/server/internal/identity/session"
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
	var cmd Command
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&cmd) != nil || decoder.Decode(new(any)) != io.EOF {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	cmd.Action = action
	token := session.Token()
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
		slog.WarnContext(ctx, "identity request rejected", "flow", session.Digest(token)[:16])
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
		"flow", session.Digest(token)[:16],
	)
	if cmd.Action == "start" {
		session.SetCookie(w, flowCookie, token, TTL)
	}
	if out.Session != "" || out.State == StateCancelled {
		session.SetCookie(w, flowCookie, "", -time.Second)
	}
	if out.Session != "" {
		session.SetCookie(w, session.Cookie, out.Session, session.Lifetime)
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(out)
}
