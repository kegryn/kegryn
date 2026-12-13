package agents

import (
	"strings"

	"github.com/kegryn/kegryn/server/internal/runtime/providers"
	"github.com/kegryn/kegryn/server/pkg/apperror"
)

func validateSave(req *SaveRequest, create bool) (*providers.ModelConfiguration, error) {
	if create && (req.Name == nil || req.Instructions == nil || req.Models == nil) {
		return nil, apperror.NewBadRequest("name, instructions and model_configuration are required")
	}
	if req.Name == nil && req.Instructions == nil && req.Status == nil && req.Models == nil {
		return nil, apperror.NewBadRequest("no agent changes")
	}
	if req.Name != nil {
		*req.Name = strings.TrimSpace(*req.Name)
		if *req.Name == "" || len(*req.Name) > 255 {
			return nil, apperror.NewBadRequest("invalid agent name")
		}
	}
	if req.Instructions != nil &&
		(strings.TrimSpace(*req.Instructions) == "" || len(*req.Instructions) > 65536) {
		return nil, apperror.NewBadRequest("invalid instructions")
	}
	if req.Status != nil && *req.Status != "active" && *req.Status != "disabled" {
		return nil, apperror.NewBadRequest("invalid agent status")
	}
	if req.Models == nil {
		return nil, nil
	}
	models, err := providers.DecodeModelConfiguration(req.Models)
	if err != nil || !models.Supported() {
		return nil, apperror.NewBadRequest("invalid model configuration")
	}
	return &models, nil
}
