package credentials

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

// A missing password is valid for an OTP-only account.
func lockPassword(ctx context.Context, q *sqlc.Queries, id uuid.UUID) (string, error) {
	credential, err := q.LockUserCredential(ctx, sqlc.LockUserCredentialParams{UserID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return credential.PasswordHash, err
}

func save(ctx context.Context, q *sqlc.Queries, id uuid.UUID, expected, hash string) error {
	if expected == "" {
		_, err := q.CreateUserCredential(ctx, sqlc.CreateUserCredentialParams{
			UserID:       id,
			PasswordHash: hash,
		})
		return err
	}
	_, err := q.ReplaceUserCredential(ctx, sqlc.ReplaceUserCredentialParams{
		UserID:               id,
		ExpectedPasswordHash: expected,
		PasswordHash:         hash,
	})
	return err
}
