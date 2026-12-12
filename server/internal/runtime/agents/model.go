package agents

import "encoding/json"

type SaveRequest struct {
	Name         *string         `json:"name"`
	Instructions *string         `json:"instructions"`
	Status       *string         `json:"status"`
	Models       json.RawMessage `json:"model_configuration"`
}
