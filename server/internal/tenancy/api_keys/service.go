package api_keys

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/identity/auth"
)

const keyPrefix = "kg_live_"

type Service struct {
	repository *Repository
	now        func() time.Time
}

func NewService(repository *Repository) *Service {
	return &Service{
		repository: repository,
		now:        time.Now,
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

	input.Name = strings.TrimSpace(input.Name)

	if err := ValidateCreate(input, s.now()); err != nil {
		return CreateResult{}, err
	}

	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return CreateResult{}, ErrUnavailable
	}

	secret := keyPrefix + base64.RawURLEncoding.EncodeToString(random)
	digest := sha256.Sum256([]byte(secret))
	hash := hex.EncodeToString(digest[:])
	prefix := secret[:len(keyPrefix)+8]

	key, err := s.repository.Create(
		ctx,
		principal,
		tenantID,
		input,
		prefix,
		hash,
	)
	if err != nil {
		return CreateResult{}, err
	}

	return CreateResult{
		APIKey: key,
		Key:    secret,
	}, nil
}

func (s *Service) List(
	ctx context.Context,
	principal auth.Principal,
	tenantID uuid.UUID,
) ([]APIKey, error) {
	if s == nil || s.repository == nil || !principal.IsValid() {
		return nil, ErrUnavailable
	}

	return s.repository.List(ctx, principal, tenantID)
}

func (s *Service) Revoke(
	ctx context.Context,
	principal auth.Principal,
	tenantID uuid.UUID,
	id uuid.UUID,
) error {
	if s == nil || s.repository == nil || !principal.IsValid() {
		return ErrUnavailable
	}

	return s.repository.Revoke(ctx, principal, tenantID, id)
}

// Authenticate resolves a presented API key without exposing its stored hash.
func (s *Service) Authenticate(ctx context.Context, secret string) (APIKey, error) {
	if s == nil || s.repository == nil || strings.TrimSpace(secret) == "" {
		return APIKey{}, ErrNotFound
	}

	digest := sha256.Sum256([]byte(secret))
	hash := hex.EncodeToString(digest[:])

	key, err := s.repository.GetActiveByHash(ctx, hash)
	if err != nil {
		return APIKey{}, err
	}

	if err := s.repository.TouchLastUsed(ctx, key.ID); err != nil {
		return APIKey{}, err
	}

	return key, nil
}
