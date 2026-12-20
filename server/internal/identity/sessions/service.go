package sessions

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/kegryn/kegryn/server/internal/database/pgconv"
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
	_, err := q.RevokeAllUserSessions(ctx, sqlc.RevokeAllUserSessionsParams{UserID: id})
	return err
}

func (s Service) List(
	ctx context.Context,
	current Current,
	req ListRequest,
) ([]sqlc.ListActiveUserSessionsRow, error) {
	var rows []sqlc.ListActiveUserSessionsRow
	err := s.Repository.WithCurrent(ctx, current, func(tx pgx.Tx, account Account) error {
		q := sqlc.New(tx)
		var err error
		rows, err = q.ListActiveUserSessions(ctx, sqlc.ListActiveUserSessionsParams{
			UserID:               account.User.ID,
			DateFrom:             pgconv.NullableTimestamptz(req.From),
			DateTo:               pgconv.NullableTimestamptz(req.To),
			AuthenticationMethod: req.AuthenticationMethod,
			SortKey:              req.SortKey,
			PageLimit:            req.Limit + 1,
			PageOffset:           req.Offset,
		})
		return err
	})
	return rows, err
}

func (s Service) Revoke(ctx context.Context, current Current, target uuid.UUID, action string) error {
	return s.Repository.WithCurrent(ctx, current, func(tx pgx.Tx, account Account) error {
		q := sqlc.New(tx)
		var err error
		if action == "logout-all" {
			err = RevokeAll(ctx, q, account.User.ID)
		} else {
			_, err = q.RevokeUserSession(
				ctx,
				sqlc.RevokeUserSessionParams{ID: target, UserID: account.User.ID},
			)
		}
		if err != nil {
			return err
		}
		return q.AuditIdentity(
			ctx,
			sqlc.AuditIdentityParams{UserID: account.User.ID, Action: "identity." + action},
		)
	})
}

func (s Service) Current(ctx context.Context, current Current) (sqlc.ResolveUserSessionRow, error) {
	var row sqlc.ResolveUserSessionRow
	err := s.Repository.WithCurrent(ctx, current, func(_ pgx.Tx, account Account) error {
		row = account.Session
		return nil
	})
	return row, err
}

func Recent(session sqlc.ResolveUserSessionRow) bool {
	return session.AuthenticatedAt.Valid && time.Since(session.AuthenticatedAt.Time) <= 10*time.Minute
}
