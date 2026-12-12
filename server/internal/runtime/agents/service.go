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

func (s *Service) Save(ctx context.Context, org, id uuid.UUID, req SaveRequest) (sqlc.ConfiguredAgent, error) {
	models, err := validateSave(&req, id == uuid.Nil)
	if err != nil {
		return sqlc.ConfiguredAgent{}, err
	}
	return s.repository.save(ctx, org, id, req, models)
}
