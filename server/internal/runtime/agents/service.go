package agents

import (
	"context"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

type Service struct {
	repository *Repository
}

func NewService(repository *Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) Publish(
	ctx context.Context,
	org, id uuid.UUID,
	req PublishRequest,
) (sqlc.ConfiguredAgentVersion, error) {
	models, err := validatePublish(req)
	if err != nil {
		return sqlc.ConfiguredAgentVersion{}, err
	}
	return s.repository.publish(ctx, sqlc.CreateAgentVersionParams{
		OrganizationID: org,
		AgentID:        id,
		Instructions:   req.Instructions,
	}, models)
}
