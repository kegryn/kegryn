package agents

import (
	"encoding/json"

	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/pkg/listquery"
)

type SaveRequest struct {
	Name         *string         `json:"name"`
	Instructions *string         `json:"instructions"`
	Status       *string         `json:"status"`
	Models       json.RawMessage `json:"model_configuration"`
}

type agentResponse struct {
	sqlc.ConfiguredAgent
	Models json.RawMessage `json:"model_configuration"`
}

type ListRequest struct {
	listquery.Page
	Status *string
}
