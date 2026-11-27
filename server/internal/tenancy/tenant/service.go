package tenant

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

func (s *Service) Create(ctx context.Context, principal auth.Principal, input CreateInput) (Tenant, error) {
	if s == nil || s.repository == nil || !principal.IsValid() {
		return Tenant{}, ErrUnavailable
	}
	input.Name = strings.TrimSpace(input.Name)
	input.Email = strings.TrimSpace(input.Email)
	if err := ValidateCreate(input); err != nil {
		return Tenant{}, err
	}
	return s.repository.Create(ctx, principal, input)
}

func (s *Service) List(ctx context.Context, principal auth.Principal) ([]Tenant, error) {
	if s == nil || s.repository == nil || !principal.IsValid() {
		return nil, ErrUnavailable
	}
	return s.repository.List(ctx, principal)
}

func (s *Service) Get(ctx context.Context, principal auth.Principal, id uuid.UUID) (Tenant, error) {
	if s == nil || s.repository == nil || !principal.IsValid() {
		return Tenant{}, ErrUnavailable
	}
	return s.repository.Get(ctx, principal, id)
}

func (s *Service) Update(ctx context.Context, principal auth.Principal, id uuid.UUID, input UpdateInput) (Tenant, error) {
	if s == nil || s.repository == nil || !principal.IsValid() {
		return Tenant{}, ErrUnavailable
	}
	if input.Name != nil {
		value := strings.TrimSpace(*input.Name)
		input.Name = &value
	}
	if input.Email != nil {
		value := strings.TrimSpace(*input.Email)
		input.Email = &value
	}
	if err := ValidateUpdate(input); err != nil {
		return Tenant{}, err
	}
	return s.repository.Update(ctx, principal, id, input)
}

func (s *Service) Disable(ctx context.Context, principal auth.Principal, id uuid.UUID) error {
	if s == nil || s.repository == nil || !principal.IsValid() {
		return ErrUnavailable
	}
	return s.repository.Disable(ctx, principal, id)
}
