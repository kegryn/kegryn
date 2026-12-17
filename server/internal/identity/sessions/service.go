package sessions

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

const Cookie = "__Host-kegryn"
const Lifetime = 30 * 24 * time.Hour

type Service struct{ Q *sqlc.Queries }

func Digest(token string) string { d := sha256.Sum256([]byte(token)); return hex.EncodeToString(d[:]) }

func Token() string { b := make([]byte, 32); rand.Read(b); return hex.EncodeToString(b) }

func Timestamp(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }

func (s Service) Issue(ctx context.Context, id uuid.UUID, method string) (string, error) {
	token := Token()
	_, e := s.Q.CreateUserSession(ctx, sqlc.CreateUserSessionParams{UserID: id, TokenHash: Digest(token), AuthenticationMethod: method, ExpiresAt: Timestamp(time.Now().Add(Lifetime))})
	if e != nil {
		return "", e
	}
	return token, nil
}

func (s Service) Resolve(ctx context.Context, token string) (uuid.UUID, uuid.UUID, error) {
	row, e := s.Q.ResolveUserSession(ctx, sqlc.ResolveUserSessionParams{TokenHash: Digest(token)})
	if e != nil {
		return uuid.Nil, uuid.Nil, e
	}
	_, e = s.Q.TouchUserSession(ctx, sqlc.TouchUserSessionParams{ID: row.ID, UserID: row.UserID, TouchBefore: Timestamp(time.Now().Add(-time.Minute))})
	return row.UserID, row.ID, e
}

func (s Service) RevokeAll(ctx context.Context, id uuid.UUID) error {
	if e := s.Q.RevokePendingExchanges(ctx, sqlc.RevokePendingExchangesParams{UserID: id}); e != nil {
		return e
	}
	_, e := s.Q.RevokeAllUserSessions(ctx, sqlc.RevokeAllUserSessionsParams{UserID: id})
	return e
}
