package credentials

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

func save(ctx context.Context, q *sqlc.Queries, id uuid.UUID, hash string) error {
	c, err := q.LockUserCredential(ctx, sqlc.LockUserCredentialParams{UserID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		_, err = q.CreateUserCredential(
			ctx,
			sqlc.CreateUserCredentialParams{UserID: id, PasswordHash: hash},
		)
		return err
	}
	if err != nil {
		return err
	}
	_, err = q.ReplaceUserCredential(
		ctx,
		sqlc.ReplaceUserCredentialParams{
			UserID:               id,
			ExpectedPasswordHash: c.PasswordHash,
			PasswordHash:         hash,
		},
	)
	return err
}
