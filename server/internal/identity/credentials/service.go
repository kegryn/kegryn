package credentials

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"golang.org/x/crypto/argon2"
)

const current = "$argon2id$v=19$m=65536,t=3,p=1$"
const previous = "$argon2id$v=19$m=65536,t=2,p=1$"

var encoding = base64.RawStdEncoding

func Hash(password string) (string, error) {
	if err := validatePassword(password); err != nil {
		return "", err
	}
	salt := make([]byte, 16)
	rand.Read(salt)
	key := argon2.IDKey([]byte(password), salt, 3, 65536, 1, 32)
	return current + encoding.EncodeToString(salt) + "$" + encoding.EncodeToString(key), nil
}

// Accept only known profiles so stored parameters cannot exhaust resources.
// Missing credentials run the same KDF with dummy material.
func verify(hash, password string) bool {
	prefix, rounds := current, uint32(3)
	if strings.HasPrefix(hash, previous) {
		prefix, rounds = previous, 2
	}
	saltText, keyText, ok := strings.Cut(strings.TrimPrefix(hash, prefix), "$")
	salt, saltErr := encoding.DecodeString(saltText)
	expected, hashErr := encoding.DecodeString(keyText)
	valid := ok && strings.HasPrefix(hash, prefix) &&
		saltErr == nil && len(salt) == 16 &&
		hashErr == nil && len(expected) == 32
	if !valid {
		salt = make([]byte, 16)
		expected = make([]byte, 32)
	}
	got := argon2.IDKey([]byte(password), salt, rounds, 65536, 1, 32)
	return subtle.ConstantTimeCompare(got, expected) == 1 && valid
}

func Authenticate(ctx context.Context, q *sqlc.Queries, id uuid.UUID, password string) error {
	c, err := q.LockUserCredential(ctx, sqlc.LockUserCredentialParams{UserID: id})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if !verify(c.PasswordHash, password) || id == uuid.Nil {
		return ErrInvalidCredentials
	}
	if strings.HasPrefix(c.PasswordHash, previous) {
		h, err := Hash(password)
		if err != nil {
			return err
		}
		_, err = q.ReplaceUserCredential(
			ctx,
			sqlc.ReplaceUserCredentialParams{
				UserID:               id,
				ExpectedPasswordHash: c.PasswordHash,
				PasswordHash:         h,
			},
		)
		return err
	}
	return nil
}

func Set(ctx context.Context, q *sqlc.Queries, id uuid.UUID, password string) error {
	h, err := Hash(password)
	if err != nil {
		return err
	}
	return save(ctx, q, id, h)
}
