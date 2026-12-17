package credentials

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"golang.org/x/crypto/argon2"
)

const current = "$argon2id$v=19$m=65536,t=3,p=1$"
const previous = "$argon2id$v=19$m=65536,t=2,p=1$"

var encoding = base64.RawStdEncoding

func Hash(password string) (string, error) {
	if utf8.RuneCountInString(strings.TrimSpace(password)) < 12 || len(password) > 256 {
		return "", errors.New("invalid password length")
	}
	salt := make([]byte, 16)
	rand.Read(salt)
	return current + encoding.EncodeToString(salt) + "$" + encoding.EncodeToString(argon2.IDKey([]byte(password), salt, 3, 65536, 1, 32)), nil
}

// Accept only known profiles so stored parameters cannot exhaust resources.
// Missing credentials run the same KDF with dummy material.
func verify(hash, password string) bool {
	prefix, rounds := current, uint32(3)
	if strings.HasPrefix(hash, previous) {
		prefix, rounds = previous, 2
	}
	a, b, ok := strings.Cut(strings.TrimPrefix(hash, prefix), "$")
	salt, e := encoding.DecodeString(a)
	expected, err := encoding.DecodeString(b)
	valid := ok && strings.HasPrefix(hash, prefix) && e == nil && err == nil && len(salt) == 16 && len(expected) == 32
	if !valid {
		salt = make([]byte, 16)
		expected = make([]byte, 32)
	}
	got := argon2.IDKey([]byte(password), salt, rounds, 65536, 1, 32)
	return subtle.ConstantTimeCompare(got, expected) == 1 && valid
}

func Authenticate(ctx context.Context, q *sqlc.Queries, id uuid.UUID, password string) error {
	c, e := q.LockUserCredential(ctx, sqlc.LockUserCredentialParams{UserID: id})
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return e
	}
	if !verify(c.PasswordHash, password) || id == uuid.Nil {
		return errors.New("invalid credentials")
	}
	if strings.HasPrefix(c.PasswordHash, previous) {
		h, e := Hash(password)
		if e != nil {
			return e
		}
		_, e = q.ReplaceUserCredential(ctx, sqlc.ReplaceUserCredentialParams{UserID: id, ExpectedPasswordHash: c.PasswordHash, PasswordHash: h})
		return e
	}
	return nil
}

func Set(ctx context.Context, q *sqlc.Queries, id uuid.UUID, password string) error {
	h, e := Hash(password)
	if e != nil {
		return e
	}
	c, e := q.LockUserCredential(ctx, sqlc.LockUserCredentialParams{UserID: id})
	if errors.Is(e, pgx.ErrNoRows) {
		_, e = q.CreateUserCredential(ctx, sqlc.CreateUserCredentialParams{UserID: id, PasswordHash: h})
		return e
	}
	if e != nil {
		return e
	}
	_, e = q.ReplaceUserCredential(ctx, sqlc.ReplaceUserCredentialParams{UserID: id, ExpectedPasswordHash: c.PasswordHash, PasswordHash: h})
	return e
}
