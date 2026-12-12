package agents

import (
	"strings"

	"github.com/kegryn/kegryn/server/internal/runtime/providers"
	"github.com/kegryn/kegryn/server/pkg/apperror"
)

func validatePublish(req PublishRequest) (providers.ModelConfiguration, error) {
	models, err := providers.DecodeModelConfiguration(req.Models)
	if err != nil || strings.TrimSpace(req.Instructions) == "" || len(req.Instructions) > 65536 {
		return models, apperror.NewBadRequest("instructions and model configuration required")
	}
	if !models.Supported() {
		return models, apperror.NewBadRequest("unsupported provider for model stage")
	}
	return models, nil
}
