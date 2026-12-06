package users

import (
	"context"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/pkg/apperror"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) ResolveBFFIdentity(ctx context.Context, issuer, subject, email, name string) (uuid.UUID, error) {
	if issuer == "" || subject == "" || email == "" {
		return uuid.Nil, apperror.NewUnauthorized("identity could not be resolved")
	}

	var profileName *string
	if name != "" {
		profileName = &name
	}

	user, err := s.repo.ResolveBFFIdentity(ctx, issuer, subject, email, profileName)
	if err != nil {
		return uuid.Nil, apperror.NewUnauthorized("identity could not be resolved")
	}

	return user.ID, nil
}
