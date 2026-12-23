package agents

import (
	"encoding/json"
	"reflect"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/runtime/providers"
	"github.com/kegryn/kegryn/server/pkg/listquery"
)

type SaveRequest struct {
	Name         *string         `json:"name,omitempty"                minLength:"1" maxLength:"255"`
	Instructions *string         `json:"instructions,omitempty"        minLength:"1" maxLength:"65536"`
	Status       *string         `json:"status,omitempty"                                              enum:"active,disabled"`
	Models       json.RawMessage `json:"model_configuration,omitempty"`
}

// Preserve the distinction between an omitted patch and an invalid null configuration.
func (SaveRequest) TransformSchema(r huma.Registry, s *huma.Schema) *huma.Schema {
	s.Properties["model_configuration"] = r.Schema(reflect.TypeFor[providers.ModelConfiguration](), true, "")
	s.MinProperties = new(1)
	return s
}

type CreateAgent SaveRequest

func (CreateAgent) TransformSchema(r huma.Registry, s *huma.Schema) *huma.Schema {
	s = SaveRequest{}.TransformSchema(r, s)
	s.Required = []string{"name", "instructions", "model_configuration"}
	return s
}

type Agent struct {
	ID               uuid.UUID                     `json:"id"                  format:"uuid"`
	OrganizationID   uuid.UUID                     `json:"organization_id"     format:"uuid"`
	Name             string                        `json:"name"`
	Instructions     string                        `json:"instructions"`
	Status           string                        `json:"status"                            enum:"active,disabled"`
	CreatedAt        time.Time                     `json:"created_at"`
	UpdatedAt        time.Time                     `json:"updated_at"`
	DeletedAt        *time.Time                    `json:"deleted_at"`
	Ready            bool                          `json:"ready"`
	Models           *providers.ModelConfiguration `json:"model_configuration"`
	AllowCallStatus  bool                          `json:"allow_call_status"`
	CallStatusToolID *string                       `json:"call_status_tool_id" format:"uuid"`
}

func (Agent) TransformSchema(_ huma.Registry, s *huma.Schema) *huma.Schema {
	s.Properties["model_configuration"] = &huma.Schema{
		AnyOf: []*huma.Schema{s.Properties["model_configuration"], {Type: "null"}},
	}
	return s
}

type ListRequest struct {
	listquery.Page
	Status *string
}
