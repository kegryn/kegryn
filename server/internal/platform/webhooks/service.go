package webhooks

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

// SecretCipher is implemented by the server's versioned encryption provider.
// Plaintext signing secrets are never persisted or returned by this service.
type SecretCipher interface {
	Encrypt(context.Context, []byte) ([]byte, int32, error)
	Decrypt(context.Context, []byte, int32) ([]byte, error)
}

type Endpoint struct {
	ID                  uuid.UUID
	TenantID            uuid.UUID
	Name                string
	URL                 string
	SubscribedEvents    []string
	Enabled             bool
	ConsecutiveFailures int32
	CreatedAt           time.Time
}

type Service struct {
	repository *Repository
	secrets    SecretCipher
}

func NewService(repository *Repository, secrets SecretCipher) *Service {
	if repository == nil || secrets == nil {
		return nil
	}
	return &Service{repository: repository, secrets: secrets}
}

func (s *Service) CreateEndpoint(ctx context.Context, actor Actor, input EndpointInput) (Endpoint, error) {
	if s == nil || s.repository == nil || s.secrets == nil {
		return Endpoint{}, ErrUnavailable
	}
	if err := actor.validate(); err != nil {
		return Endpoint{}, err
	}
	input.TenantID = actor.TenantID
	if err := input.Validate(); err != nil {
		return Endpoint{}, err
	}
	ciphertext, keyVersion, err := s.secrets.Encrypt(ctx, input.SigningSecret)
	if err != nil {
		return Endpoint{}, fmt.Errorf("webhooks: encrypt signing secret: %w", err)
	}
	stored, err := s.repository.CreateEndpoint(ctx, actor, input, ciphertext, keyVersion)
	if err != nil {
		return Endpoint{}, err
	}
	return endpointFromSQLC(stored), nil
}

func (s *Service) GetEndpoint(ctx context.Context, actor Actor, endpointID uuid.UUID) (Endpoint, error) {
	if s == nil || s.repository == nil {
		return Endpoint{}, ErrUnavailable
	}
	stored, err := s.repository.GetEndpoint(ctx, actor, endpointID)
	if err != nil {
		return Endpoint{}, err
	}
	return endpointFromSQLC(stored), nil
}

func (s *Service) ListEndpoints(ctx context.Context, actor Actor) ([]Endpoint, error) {
	if s == nil || s.repository == nil {
		return nil, ErrUnavailable
	}
	stored, err := s.repository.ListEndpoints(ctx, actor)
	if err != nil {
		return nil, err
	}
	endpoints := make([]Endpoint, 0, len(stored))
	for _, endpoint := range stored {
		endpoints = append(endpoints, endpointFromSQLC(endpoint))
	}
	return endpoints, nil
}

func (s *Service) SetEndpointEnabled(ctx context.Context, actor Actor, endpointID uuid.UUID, enabled bool) (Endpoint, error) {
	if s == nil || s.repository == nil {
		return Endpoint{}, ErrUnavailable
	}
	var reason *string
	if !enabled {
		manual := "manual"
		reason = &manual
	}
	stored, err := s.repository.SetEndpointEnabled(ctx, actor, endpointID, enabled, reason)
	if err != nil {
		return Endpoint{}, err
	}
	return endpointFromSQLC(stored), nil
}

func (s *Service) DeleteEndpoint(ctx context.Context, actor Actor, endpointID uuid.UUID) error {
	if s == nil || s.repository == nil {
		return ErrUnavailable
	}
	return s.repository.DeleteEndpoint(ctx, actor, endpointID)
}

// IngestEvent must be called with the transaction used by the durable
// JetStream consumer. Snapshot persistence and fan-out commit atomically.
func (s *Service) IngestEvent(ctx context.Context, tx pgx.Tx, event EventSnapshot) (uuid.UUID, error) {
	if s == nil || s.repository == nil {
		return uuid.Nil, ErrUnavailable
	}
	return s.repository.IngestEvent(ctx, tx, event)
}

func (s *Service) decryptSigningSecret(ctx context.Context, ciphertext []byte, keyVersion int32) ([]byte, error) {
	if s == nil || s.secrets == nil {
		return nil, ErrUnavailable
	}
	secret, err := s.secrets.Decrypt(ctx, ciphertext, keyVersion)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrSecretDecryption, err)
	}
	if len(secret) < 32 {
		return nil, ErrSecretDecryption
	}
	return secret, nil
}

func endpointFromSQLC(stored sqlc.WebhookEndpoint) Endpoint {
	return Endpoint{
		ID:                  stored.ID,
		TenantID:            stored.TenantID,
		Name:                stored.Name,
		URL:                 stored.Url,
		SubscribedEvents:    append([]string(nil), stored.SubscribedEvents...),
		Enabled:             stored.Enabled,
		ConsecutiveFailures: stored.ConsecutiveFailures,
		CreatedAt:           stored.CreatedAt.Time.UTC(),
	}
}
