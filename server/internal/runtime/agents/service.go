package agents

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/pkg/apperror"
)

type Service struct{ repository *Repository }

func NewService(repository *Repository) *Service { return &Service{repository: repository} }

type PublishRequest struct {
	Instructions string          `json:"instructions"`
	Models       json.RawMessage `json:"model_configuration"`
}

func (s *Service) Publish(
	ctx context.Context,
	org, id uuid.UUID,
	req PublishRequest,
) (sqlc.ConfiguredAgentVersion, error) {
	var zero sqlc.ConfiguredAgentVersion
	models, err := DecodeModelConfiguration(req.Models)
	if err != nil || strings.TrimSpace(req.Instructions) == "" || len(req.Instructions) > 65536 {
		return zero, apperror.NewBadRequest("instructions and model configuration required")
	}
	if !supported(models) {
		return zero, apperror.NewBadRequest("unsupported provider for model stage")
	}
	return s.repository.publish(ctx, sqlc.CreateAgentVersionParams{
		OrganizationID: org, AgentID: id, Instructions: req.Instructions,
	}, models)
}

type CredentialRequest struct {
	Name     string `json:"name"`
	Provider string `json:"provider"`
	Key      string `json:"api_key"`
}

func (s *Service) CreateCredential(
	ctx context.Context,
	org uuid.UUID,
	req CredentialRequest,
) (sqlc.CreateProviderCredentialRow, error) {
	var zero sqlc.CreateProviderCredentialRow
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || len(req.Name) > 128 {
		return zero, apperror.NewBadRequest("credential name required (maximum 128 bytes)")
	}
	switch req.Provider {
	case "assemblyai", "deepgram", "openai", "gemini":
	default:
		return zero, apperror.NewBadRequest("unsupported provider")
	}
	if strings.TrimSpace(req.Key) == "" || len(req.Key) > 8192 || strings.ContainsAny(req.Key, "\r\n") {
		return zero, apperror.NewBadRequest("invalid provider key")
	}
	id := uuid.New()
	encrypted, err := s.repository.cipher.EncryptForScope(credentialScope(org, id, req.Provider), req.Key)
	if err != nil {
		return zero, err
	}
	created, err := s.repository.queries.CreateProviderCredential(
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
