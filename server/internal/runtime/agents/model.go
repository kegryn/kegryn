package agents

import "encoding/json"

type PublishRequest struct {
	Instructions string          `json:"instructions"`
	Models       json.RawMessage `json:"model_configuration"`
}
