package agents

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/pkg/apperror"
)

type Service struct{ repository *Repository }

func NewService(repository *Repository) *Service { return &Service{repository: repository} }

type PublishRequest struct {
	Instructions string          `json:"instructions"`
	Models       json.RawMessage `json:"model_configuration"`
}

func (s *Service) Publish(ctx context.Context, org, id uuid.UUID, req PublishRequest) (sqlc.AgentVersion, error) {
	var zero sqlc.AgentVersion
	models, err := DecodeModelConfiguration(req.Models)
	if err != nil || strings.TrimSpace(req.Instructions) == "" || len(req.Instructions) > 65536 {
		return zero, apperror.NewBadRequest("instructions and model configuration required")
	}
	if !supported(models) {
		return zero, apperror.NewBadRequest("unsupported provider for model stage")
	}
	for _, ref := range []ModelReference{models.STT, models.LLM, models.TTS} {
		if !strings.HasPrefix(ref.CredentialRef, "managed:") {
			return zero, apperror.NewBadRequest("managed credential required")
		}
		if _, err := s.repository.Resolve(ctx, org, ref); err != nil {
			return zero, err
		}
	}
	// Store the validated representation only.
	config, err := json.Marshal(models)
	if err != nil {
		return zero, err
	}
	return s.repository.publish(
		ctx,
		sqlc.CreateAgentVersionParams{
			OrganizationID:     org,
			AgentID:            id,
			Instructions:       req.Instructions,
			ModelConfiguration: config,
		},
	)
}

type CredentialRequest struct {
	Provider string `json:"provider"`
	Key      string `json:"api_key"`
}

func (s *Service) CreateCredential(
	ctx context.Context,
	org uuid.UUID,
	req CredentialRequest,
) (sqlc.CreateRuntimeCredentialRow, error) {
	var zero sqlc.CreateRuntimeCredentialRow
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
	return s.repository.queries.CreateRuntimeCredential(
		ctx,
		sqlc.CreateRuntimeCredentialParams{
			ID:             id,
			OrganizationID: org,
			Provider:       req.Provider,
			Ciphertext:     encrypted,
		},
	)
}
