package providers

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/security/encryption"
	"github.com/kegryn/kegryn/server/pkg/apperror"
)

type Service struct {
	registry   registryPool
	repository *Repository
	cipher     *encryption.Cipher
}

func NewService(repo *Repository, cipher *encryption.Cipher, workers ...Registry) *Service {
	return &Service{
		registry:   registryPool{workers: workers},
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
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := s.verify(ctx, req.Provider, req.Key, nil); err != nil {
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

// VerifyModels runs before opening the agent write transaction. Each binding
// must still reference the exact ciphertext verified here when it is saved.
func (s *Service) VerifyModels(ctx context.Context, org uuid.UUID, cfg *ModelConfiguration) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	groups := make(map[uuid.UUID][]sqlc.ListCredentialModelsRow)
	credentials := make(map[uuid.UUID]sqlc.GetActiveProviderCredentialRow)
	for _, stage := range []struct {
		role string
		ref  *ModelReference
	}{
		{"stt", &cfg.STT}, {"llm", &cfg.LLM}, {"tts", &cfg.TTS},
	} {
		ref := stage.ref
		id, err := uuid.Parse(ref.CredentialID)
		if err != nil || id == uuid.Nil {
			return apperror.NewBadRequest("credential_id must be a UUID")
		}
		row, ok := credentials[id]
		if !ok {
			row, err = s.repository.active(ctx, org, id)
			if err != nil {
				return err
			}
			credentials[id] = row
		}
		if row.Provider != ref.Provider {
			return apperror.NewBadRequest("credential provider mismatch")
		}
		ref.verifiedCiphertext = row.Ciphertext
		groups[id] = append(groups[id], sqlc.ListCredentialModelsRow{Role: stage.role, Model: ref.Model})
	}
	for id, models := range groups {
		row := credentials[id]
		key, err := s.cipher.DecryptForScope(credentialScope(org, id, row.Provider), row.Ciphertext)
		if err != nil {
			return err
		}
		if err := s.verify(ctx, row.Provider, key, models); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) Rotate(ctx context.Context, org, id uuid.UUID, key string) error {
	if err := validateKey(key); err != nil {
		return err
	}
	return s.verifyCredential(ctx, org, id, key)
}

func (s *Service) Verify(ctx context.Context, org, id uuid.UUID) error {
	return s.verifyCredential(ctx, org, id, "")
}

func (s *Service) verifyCredential(ctx context.Context, org, id uuid.UUID, replacement string) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	row, err := s.repository.active(ctx, org, id)
	if err != nil {
		return err
	}
	models, err := s.repository.models(ctx, org, id)
	if err != nil {
		return err
	}
	scope := credentialScope(org, id, row.Provider)
	key := replacement
	if replacement == "" {
		key, err = s.cipher.DecryptForScope(scope, row.Ciphertext)
		if err != nil {
			return err
		}
	}
	if err := s.verify(ctx, row.Provider, key, models); err != nil {
		// Never disable the existing key on a failed replacement or a provider outage.
		if replacement == "" && errors.Is(err, errRejectedCredential) {
			if invalidateErr := s.repository.invalidate(ctx, org, id, row.Ciphertext); invalidateErr != nil {
				return invalidateErr
			}
		}
		return err
	}
	encrypted, err := s.cipher.EncryptForScope(scope, key)
	if err != nil {
		return err
	}
	return s.repository.rotate(ctx, sqlc.RotateProviderCredentialParams{
		ID:             id,
		OrganizationID: org,
		Previous:       row.Ciphertext,
		Replacement:    encrypted,
	}, models)
}
