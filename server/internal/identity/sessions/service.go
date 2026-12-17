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

type Service struct {
	Q          *sqlc.Queries
	Repository Repository
}

func Digest(token string) string {
	d := sha256.Sum256([]byte(token))
	return hex.EncodeToString(d[:])
}

func Token() string {
	b := make([]byte, 32)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func Timestamp(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }

func Issue(ctx context.Context, q *sqlc.Queries, id uuid.UUID, method string) (string, error) {
	token := Token()
	_, err := q.CreateUserSession(
		ctx,
		sqlc.CreateUserSessionParams{
			UserID:               id,
			TokenHash:            Digest(token),
			AuthenticationMethod: method,
			ExpiresAt:            Timestamp(time.Now().Add(Lifetime)),
		},
	)
	if err != nil {
		return "", err
	}
	return token, nil
}

func (s Service) Resolve(ctx context.Context, token string) (uuid.UUID, uuid.UUID, error) {
	row, err := s.Q.ResolveUserSession(ctx, sqlc.ResolveUserSessionParams{TokenHash: Digest(token)})
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	_, err = s.Q.TouchUserSession(
		ctx,
		sqlc.TouchUserSessionParams{
			ID:          row.ID,
			UserID:      row.UserID,
			TouchBefore: Timestamp(time.Now().Add(-time.Minute)),
		},
	)
	return row.UserID, row.ID, err
}

func RevokeAll(ctx context.Context, q *sqlc.Queries, id uuid.UUID) error {
	if err := q.RevokePendingExchanges(ctx, sqlc.RevokePendingExchangesParams{UserID: id}); err != nil {
		return err
	}
	_, err := q.RevokeAllUserSessions(ctx, sqlc.RevokeAllUserSessionsParams{UserID: id})
	return err
}

func (s Service) List(ctx context.Context, current Current) ([]sqlc.ListActiveUserSessionsRow, error) {
	var rows []sqlc.ListActiveUserSessionsRow
	err := s.Repository.WithCurrent(ctx, current, func(q *sqlc.Queries, user sqlc.User) error {
		var err error
		rows, err = q.ListActiveUserSessions(ctx, sqlc.ListActiveUserSessionsParams{UserID: user.ID})
		return err
	})
	return rows, err
}

func (s Service) Revoke(ctx context.Context, current Current, target uuid.UUID, action string) error {
	return s.Repository.WithCurrent(ctx, current, func(q *sqlc.Queries, user sqlc.User) error {
		var err error
		if action == "logout-all" {
			err = RevokeAll(ctx, q, user.ID)
		} else {
			_, err = q.RevokeUserSession(ctx, sqlc.RevokeUserSessionParams{ID: target, UserID: user.ID})
		}
		if err != nil {
			return err
		}
		return q.AuditIdentity(
			ctx,
			sqlc.AuditIdentityParams{UserID: user.ID, Action: "identity." + action},
		)
	})
}

func (s Service) Current(ctx context.Context, current Current) (sqlc.GetCurrentSessionRow, error) {
	var row sqlc.GetCurrentSessionRow
	err := s.Repository.WithCurrent(ctx, current, func(q *sqlc.Queries, user sqlc.User) error {
		var err error
		row, err = q.GetCurrentSession(ctx, sqlc.GetCurrentSessionParams{
			ID:     current.SessionID,
			UserID: user.ID,
		})
		return err
	})
	return row, err
}
