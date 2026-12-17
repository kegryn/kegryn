package authentication

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/identity/sessions"
	"github.com/kegryn/kegryn/server/internal/platform/email"
	"github.com/ulule/limiter/v3"
)

const flowCookie = "__Host-kegryn-flow"

type Mailer interface {
	Send(context.Context, string, string, string) (string, error)
}

type Handler struct {
	DB      *pgxpool.Pool
	Service Service
	Mail    Mailer
	Store   limiter.Store
	Origin  string
}

func Cookie(w http.ResponseWriter, name, value string, ttl time.Duration) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: int(ttl.Seconds())})
}

func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	w.Header().Set("Cache-Control", "no-store")
	if r.Header.Get("Origin") != h.Origin || h.Origin == "" {
		w.WriteHeader(403)
		return
	}
	var c Command
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	d.DisallowUnknownFields()
	if d.Decode(&c) != nil {
		w.WriteHeader(400)
		return
	}
	token := sessions.Token()
	if c.Action != "start" {
		cookie, e := r.Cookie(flowCookie)
		if e != nil || len(cookie.Value) != 64 {
			w.WriteHeader(401)
			return
		}
		token = cookie.Value
	}
	var out Result
	e := pgx.BeginFunc(ctx, h.DB, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		var err error
		switch c.Action {
		case "start":
			out, err = h.Service.Start(ctx, q, token)
			if err == nil && c.Email != "" {
				out, err = h.Service.Advance(ctx, q, token, Command{Action: "identify", Version: out.Version, Email: c.Email})
			}
		case "exchange":
			out, err = h.Service.Exchange(ctx, q, token, c)
		default:
			if c.Action == "authenticate" || c.Action == "verify" || c.Action == "otp" || c.Action == "recover" {
				f, e := q.GetActiveAuthFlow(ctx, sqlc.GetActiveAuthFlowParams{TokenHash: sessions.Digest(token)})
				if e != nil || f.Identifier == nil || c.Version != f.Version {
					return ErrDenied
				}
				class, limit := c.Action, int64(10)
				if class == "otp" || class == "recover" {
					class = "send"
					limit = 5
				}
				budget, e := limiter.New(h.Store, limiter.Rate{Period: 10 * time.Minute, Limit: limit}).Get(ctx, "identity:"+class+":"+sessions.Digest(*f.Identifier))
				if e != nil || budget.Reached {
					return ErrLimited
				}
			}
			out, err = h.Service.Advance(ctx, q, token, c)
		}
		return err
	})
	if e != nil || out.State == "rejected" {
		slog.WarnContext(ctx, "identity request rejected", "flow", sessions.Digest(token)[:16])
		if errors.Is(e, ErrLimited) {
			w.WriteHeader(429)
		} else {
			w.WriteHeader(401)
		}
		return
	}
	if out.delivery != "" {
		html, err := email.NewRenderer().VerificationCode(out.delivery)
		if err == nil {
			_, err = h.Mail.Send(ctx, *out.Email, "Your Kegryn verification code", html)
		}
		if err != nil {
			slog.ErrorContext(ctx, "verification delivery failed")
			w.WriteHeader(503)
			return
		}
	}
	slog.InfoContext(ctx, "identity transition", "action", c.Action, "state", out.State, "flow", sessions.Digest(token)[:16])
	if c.Action == "start" {
		Cookie(w, flowCookie, token, TTL)
	}
	if out.Session != "" || out.State == "cancelled" {
		Cookie(w, flowCookie, "", -time.Second)
	}
	if out.Session != "" {
		Cookie(w, sessions.Cookie, out.Session, sessions.Lifetime)
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(out)
}
