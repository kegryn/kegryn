package members

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/identity/auth"
)

type Service struct {
	repository *Repository
}

func NewService(repository *Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) List(
	ctx context.Context,
	principal auth.Principal,
	tenantID uuid.UUID,
) ([]Member, error) {
	if s == nil || s.repository == nil || !principal.IsValid() {
		return nil, ErrUnavailable
	}
	if tenantID == uuid.Nil {
		return nil, ErrInvalidInput
	}

	return s.repository.List(ctx, principal, tenantID)
}

func (s *Service) Get(
	ctx context.Context,
	principal auth.Principal,
	tenantID uuid.UUID,
	userID uuid.UUID,
) (Member, error) {
	if s == nil || s.repository == nil || !principal.IsValid() {
		return Member{}, ErrUnavailable
	}
	if tenantID == uuid.Nil || userID == uuid.Nil {
		return Member{}, ErrInvalidInput
	}

	return s.repository.Get(ctx, principal, tenantID, userID)
}

func (s *Service) UpdateRole(
	ctx context.Context,
	principal auth.Principal,
	tenantID uuid.UUID,
	userID uuid.UUID,
	input UpdateRoleInput,
) (Member, error) {
	if s == nil || s.repository == nil || !principal.IsValid() {
		return Member{}, ErrUnavailable
	}
	if tenantID == uuid.Nil || userID == uuid.Nil {
		return Member{}, ErrInvalidInput
	}

	input.Role = Role(strings.TrimSpace(string(input.Role)))
	if err := ValidateUpdateRole(input); err != nil {
		return Member{}, err
	}

	return s.repository.UpdateRole(ctx, principal, tenantID, userID, input)
}

func (s *Service) Remove(
	ctx context.Context,
	principal auth.Principal,
	tenantID uuid.UUID,
	userID uuid.UUID,
) error {
	if s == nil || s.repository == nil || !principal.IsValid() {
		return ErrUnavailable
	}
	if tenantID == uuid.Nil || userID == uuid.Nil {
		return ErrInvalidInput
	}

	return s.repository.Remove(ctx, principal, tenantID, userID)
}
