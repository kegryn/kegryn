package users

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/kegryn/kegryn/server/internal/integrations/stytch"
)

type Repository interface {
	UpsertByIdentity(context.Context, string, string, Profile) (User, error)
	GetByIdentity(context.Context, string, string) (User, error)
}

type IdentityProvider interface {
	GetUserProfile(context.Context, string) (stytch.UserProfile, error)
}

// Service resolves Stytch identities to durable Kegryn users.
type Service struct {
	repository Repository
	identity   IdentityProvider
}

func NewService(repository Repository, identity IdentityProvider) *Service {
	return &Service{repository: repository, identity: identity}
}

// Provision creates or updates the Kegryn user associated with a verified Stytch identity.
func (s *Service) Provision(ctx context.Context, stytchUserID string) (User, error) {
	if s == nil || s.repository == nil || s.identity == nil {
		return User{}, ErrUnavailable
	}
	stytchUserID = strings.TrimSpace(stytchUserID)
	if ctx == nil || stytchUserID == "" {
		return User{}, ErrInvalidProfile
	}

	profile, err := s.identity.GetUserProfile(ctx, stytchUserID)
	if err != nil {
		if errors.Is(err, stytch.ErrIncompleteUserProfile) {
			return User{}, ErrInvalidProfile
		}
		return User{}, fmt.Errorf("%w: %v", ErrIdentityProviderUnavailable, err)
	}
	if profile.UserID != stytchUserID || strings.TrimSpace(profile.Email) == "" {
		return User{}, ErrInvalidProfile
	}

	input := Profile{
		Email:         strings.TrimSpace(profile.Email),
		EmailVerified: profile.EmailVerified,
		FullName:      profile.FullName,
		AvatarURL:     profile.AvatarURL,
	}
	user, err := s.repository.UpsertByIdentity(ctx, IdentityIssuerStytch, stytchUserID, input)
	if err != nil {
		if errors.Is(err, ErrEmailConflict) {
			return User{}, ErrEmailConflict
		}
		return User{}, fmt.Errorf("%w: upsert user: %v", ErrUnavailable, err)
	}
	return user, nil
}

// GetByIdentity returns an existing Kegryn user without creating one.
func (s *Service) GetByIdentity(ctx context.Context, stytchUserID string) (User, error) {
	if s == nil || s.repository == nil {
		return User{}, ErrUnavailable
	}
	stytchUserID = strings.TrimSpace(stytchUserID)
	if ctx == nil || stytchUserID == "" {
		return User{}, ErrNotFound
	}

	user, err := s.repository.GetByIdentity(ctx, IdentityIssuerStytch, stytchUserID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return User{}, ErrNotFound
		}
		return User{}, fmt.Errorf("%w: get user: %v", ErrUnavailable, err)
	}
	return user, nil
}
