package identity

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/identity/authentication"
	"github.com/kegryn/kegryn/server/internal/identity/sessions"
	"github.com/kegryn/kegryn/server/internal/identity/users"
	"github.com/kegryn/kegryn/server/internal/security/authn"
)

func (m *Module) account(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		p, ok := authn.PrincipalFromContext(ctx)
		if !ok || r.Header.Get("Origin") != m.Auth.Origin {
			w.WriteHeader(403)
			return
		}
		id := p.Subject.ID
		var input struct {
			Name *string
			ID   uuid.UUID
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&input) != nil {
			w.WriteHeader(400)
			return
		}
		var result any
		clear := false
		err := pgx.BeginFunc(ctx, m.Auth.DB, func(tx pgx.Tx) error {
			q := sqlc.New(tx)
			u, e := q.LockActiveIdentityUser(ctx, sqlc.LockActiveIdentityUserParams{ID: id})
			if e != nil {
				return e
			}
			cookie, e := r.Cookie(sessions.Cookie)
			if e != nil {
				return e
			}
			if _, e = q.ResolveUserSession(ctx, sqlc.ResolveUserSessionParams{TokenHash: sessions.Digest(cookie.Value)}); e != nil {
				return e
			}
			switch action {
			case "sessions":
				result, e = q.ListActiveUserSessions(ctx, sqlc.ListActiveUserSessionsParams{UserID: id})
				return e
			case "profile":
				if input.Name != nil {
					u, e = (users.Service{Q: q}).Rename(ctx, id, *input.Name)
				}
				result = u
				if input.Name == nil {
					return nil
				}
			case "logout-all":
				clear = true
				e = (sessions.Service{Q: q}).RevokeAll(ctx, id)
			case "logout", "revoke":
				if action == "logout" {
					input.ID = p.Credential.ID
				}
				clear = input.ID == p.Credential.ID
				_, e = q.RevokeUserSession(ctx, sqlc.RevokeUserSessionParams{ID: input.ID, UserID: id})
			}
			if e != nil {
				return e
			}
			return q.AuditIdentity(ctx, sqlc.AuditIdentityParams{Action: "identity." + action, UserID: id})
		})
		if err != nil {
			w.WriteHeader(400)
			return
		}
		if clear {
			authentication.Cookie(w, sessions.Cookie, "", -time.Second)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(result)
	}
}
