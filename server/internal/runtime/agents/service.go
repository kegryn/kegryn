package agents

import (
	"context"

	"github.com/google/uuid"
)

type Service struct {
	repository *Repository
}

func NewService(repository *Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) LoadModels(ctx context.Context, organizationID, versionID uuid.UUID) (ModelConfiguration, error) {
	version, err := s.repository.GetVersion(ctx, organizationID, versionID)
	if err != nil {
		return ModelConfiguration{}, err
	}
	return DecodeModelConfiguration(version.ModelConfiguration)
}
