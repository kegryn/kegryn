package providers

import (
	"github.com/kegryn/kegryn/server/pkg/apperror"
	"github.com/kegryn/kegryn/server/pkg/listquery"
)

// ModelReference identifies a customer-selected model without embedding secrets.
type ModelReference struct {
	verifiedCiphertext string
	Provider           string `json:"provider"`
	Model              string `json:"model"`
	CredentialID       string `json:"credential_id,omitempty"`
	CredentialRef      string `json:"credential_ref,omitempty"` // Legacy mounted secret only.
}

type ModelConfiguration struct {
	STT ModelReference `json:"stt"`
	LLM ModelReference `json:"llm"`
	TTS ModelReference `json:"tts"`
}

type CredentialRequest struct {
	Name     string `json:"name"`
	Provider string `json:"provider"`
	Key      string `json:"api_key"`
}

type RotationRequest struct {
	Key string `json:"api_key"`
}

type Provider struct {
	Name                   string   `json:"name"`
	Roles                  []string `json:"roles"`
	CredentialVerification bool     `json:"credential_verification"`
	ModelValidation        bool     `json:"model_validation"`
}

var errRejectedCredential = apperror.NewBadRequest("provider rejected credential or permissions")

type ListRequest struct {
	listquery.Page
	Provider *string
}

type CatalogRequest struct {
	listquery.Page
	Role *string
}
