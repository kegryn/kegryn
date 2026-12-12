package providers

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/security/encryption"
	"github.com/kegryn/kegryn/server/pkg/apperror"
)

type Service struct {
	repository *Repository
	cipher     *encryption.Cipher
}

func NewService(repo *Repository, cipher *encryption.Cipher) *Service {
	return &Service{
		repository: repo,
		cipher:     cipher,
	}
}

func (s *Service) List(ctx context.Context, org uuid.UUID) ([]sqlc.ListProviderCredentialsRow, error) {
	return s.repository.list(ctx, org)
}

func (s *Service) Revoke(ctx context.Context, org, id uuid.UUID) error {
	err := s.repository.revoke(ctx, org, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.NewNotFound("provider credential not found")
	}
	return err
}

func credentialScope(org, id uuid.UUID, provider string) string {
	return "runtime/" + org.String() + "/" + provider + "/" + id.String()
}

// Resolve only managed references. Local configurations can use mounted worker secrets.
func (s *Service) Resolve(ctx context.Context, org uuid.UUID, ref ModelReference) (string, error) {
	if ref.CredentialID == "" {
		return "", nil
	}
	id, err := uuid.Parse(ref.CredentialID)
	if err != nil {
		return "", apperror.NewBadRequest("invalid credential reference")
	}
	encrypted, err := s.repository.encrypted(ctx, org, id, ref.Provider)
	if err != nil {
		return "", err
	}
	return s.cipher.DecryptForScope(credentialScope(org, id, ref.Provider), encrypted)
}

func (s *Service) CreateCredential(
	ctx context.Context,
	org uuid.UUID,
	req CredentialRequest,
) (sqlc.CreateProviderCredentialRow, error) {
	var zero sqlc.CreateProviderCredentialRow
	req.Name = strings.TrimSpace(req.Name)
	if err := validateCredential(req); err != nil {
		return zero, err
	}
	id := uuid.New()
	encrypted, err := s.cipher.EncryptForScope(credentialScope(org, id, req.Provider), req.Key)
	if err != nil {
		return zero, err
	}
	created, err := s.repository.create(
		ctx,
		sqlc.CreateProviderCredentialParams{
			ID:             id,
			OrganizationID: org,
			Provider:       req.Provider,
			Name:           req.Name,
			Ciphertext:     encrypted,
		},
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return zero, apperror.NewConflict("credential name already in use for this provider")
	}
	return created, err
}
