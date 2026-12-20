package agents

import (
	"context"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/runtime/providers"
	"github.com/kegryn/kegryn/server/pkg/apperror"
)

type Service struct {
	credentials *providers.Service
	repository  *Repository
}

func NewService(repository *Repository, credentials *providers.Service) *Service {
	return &Service{
		credentials: credentials,
		repository:  repository,
	}
}

func (s *Service) Save(
	ctx context.Context,
	org, id uuid.UUID,
	req SaveRequest,
) (sqlc.ConfiguredAgent, error) {
	models, err := validateSave(&req, id == uuid.Nil)
	if err != nil {
		return sqlc.ConfiguredAgent{}, err
	}
	// A status-only activation must recheck the stored models as well.
	if models == nil && req.Status != nil && *req.Status == "active" {
		row, err := s.repository.queries.GetAgent(ctx, sqlc.GetAgentParams{
			OrganizationID: org,
			ID:             id,
		})
		if err != nil {
			return sqlc.ConfiguredAgent{}, err
		}
		cfg, err := providers.DecodeModelConfiguration(row.ModelConfiguration)
		if err != nil {
			return sqlc.ConfiguredAgent{}, apperror.NewConflict("agent requires three provider bindings")
		}
		models = &cfg
	}
	if models != nil {
		if err := s.credentials.VerifyModels(ctx, org, models); err != nil {
			return sqlc.ConfiguredAgent{}, err
		}
	}
	return s.repository.save(ctx, org, id, req, models)
}

func (s *Service) List(ctx context.Context, org uuid.UUID, req ListRequest) ([]sqlc.ConfiguredAgent, error) {
	return s.repository.list(ctx, org, req)
}
