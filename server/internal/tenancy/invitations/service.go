package invitations

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"strings"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/identity/auth"
)

type Service struct {
	repository *Repository
	publisher  Publisher
}

func NewService(repository *Repository, publisher Publisher) *Service {
	return &Service{
		repository: repository,
		publisher:  publisher,
	}
}

func (s *Service) Create(
	ctx context.Context,
	principal auth.Principal,
	tenantID uuid.UUID,
	input CreateInput,
) (CreateResult, error) {
	if s == nil || s.repository == nil || !principal.IsValid() {
		return CreateResult{}, ErrUnavailable
	}
	if tenantID == uuid.Nil {
		return CreateResult{}, ErrInvalidInput
	}

	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	input.Role = Role(strings.ToLower(strings.TrimSpace(string(input.Role))))
	if input.Role == "" {
		input.Role = RoleMember
	}
	if err := ValidateCreate(input); err != nil {
		return CreateResult{}, err
	}

	token, err := generateToken()
	if err != nil {
		return CreateResult{}, ErrUnavailable
	}

	invitation, err := s.repository.Create(ctx, principal, tenantID, input, token)
	if err != nil {
		return CreateResult{}, err
	}
	if s.publisher != nil {
		if err := s.publisher.PublishInvitationCreated(ctx, invitation, token); err != nil {
			return CreateResult{}, err
		}
	}

	return CreateResult{
		Invitation: invitation,
		Token:      token,
	}, nil
}

func (s *Service) List(
	ctx context.Context,
	principal auth.Principal,
	tenantID uuid.UUID,
) ([]Invitation, error) {
	if s == nil || s.repository == nil || !principal.IsValid() {
		return nil, ErrUnavailable
	}
	if tenantID == uuid.Nil {
		return nil, ErrInvalidInput
	}

	return s.repository.List(ctx, principal, tenantID)
}

func (s *Service) Revoke(
	ctx context.Context,
	principal auth.Principal,
	tenantID uuid.UUID,
	invitationID uuid.UUID,
) error {
	if s == nil || s.repository == nil || !principal.IsValid() {
		return ErrUnavailable
	}
	if tenantID == uuid.Nil || invitationID == uuid.Nil {
		return ErrInvalidInput
	}

	return s.repository.Revoke(ctx, principal, tenantID, invitationID)
}

func (s *Service) Accept(
	ctx context.Context,
	principal auth.Principal,
	input AcceptInput,
) (Invitation, error) {
	if s == nil || s.repository == nil || !principal.IsValid() {
		return Invitation{}, ErrUnavailable
	}
	input.Token = strings.TrimSpace(input.Token)
	if err := ValidateAccept(input); err != nil {
		return Invitation{}, err
	}

	return s.repository.Accept(ctx, principal, input)
}

func generateToken() (string, error) {
	value := make([]byte, 32)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}

	return base64.RawURLEncoding.EncodeToString(value), nil
}
