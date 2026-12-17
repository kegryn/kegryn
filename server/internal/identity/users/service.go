package users

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

type Service struct{ Q *sqlc.Queries }

func (s Service) ByEmail(ctx context.Context, email string) (sqlc.User, error) {
	address, err := Normalize(email)
	if err != nil {
		return sqlc.User{}, err
	}
	return s.Q.GetActiveIdentityUserByEmail(ctx, sqlc.GetActiveIdentityUserByEmailParams{Email: address})
}

func (s Service) ByID(ctx context.Context, id uuid.UUID) (sqlc.User, error) {
	return s.Q.GetUserByID(ctx, sqlc.GetUserByIDParams{ID: id})
}

func name(value string) (*string, error) {
	value = strings.TrimSpace(value)
	if len(value) > 128 || strings.ContainsAny(value, "\r\n\x00") {
		return nil, errors.New("invalid name")
	}
	if value == "" {
		return nil, nil
	}
	return &value, nil
}

func (s Service) Register(ctx context.Context, f sqlc.AuthFlow, value string) (sqlc.User, error) {
	if f.State != "registration" || !f.VerifiedAt.Valid || f.Identifier == nil || f.UserID != nil {
		return sqlc.User{}, errors.New("verification required")
	}
	n, e := name(value)
	if e != nil {
		return sqlc.User{}, e
	}
	return s.Q.CreateVerifiedIdentityUser(ctx, sqlc.CreateVerifiedIdentityUserParams{Email: *f.Identifier, Name: n})
}

func (s Service) Rename(ctx context.Context, id uuid.UUID, value string) (sqlc.User, error) {
	n, e := name(value)
	if e != nil {
		return sqlc.User{}, e
	}
	return s.Q.UpdateIdentityUserName(ctx, sqlc.UpdateIdentityUserNameParams{ID: id, Name: n})
}
