package providers

import (
	"time"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/pkg/apperror"
	"github.com/kegryn/kegryn/server/pkg/listquery"
)

// ModelReference identifies a customer-selected model without embedding secrets.
type ModelReference struct {
	verifiedCiphertext string
	Provider           string `json:"provider"`
	Model              string `json:"model"                    minLength:"1" maxLength:"255"`
	CredentialID       string `json:"credential_id,omitempty"                                required:"true" format:"uuid"`
	CredentialRef      string `json:"credential_ref,omitempty"                                                             hidden:"true"` // Legacy mounted secret only.
}

type ModelConfiguration struct {
	STT ModelReference `json:"stt"`
	LLM ModelReference `json:"llm"`
	TTS ModelReference `json:"tts"`
}

type CredentialRequest struct {
	Name     string `json:"name"`
	Provider string `json:"provider"`
	Key      string `json:"api_key"  writeOnly:"true" minLength:"1" maxLength:"8192"`
}

type RotationRequest struct {
	Key string `json:"api_key" writeOnly:"true" minLength:"1" maxLength:"8192"`
}

type Provider struct {
	Name                   string   `json:"name"`
	Roles                  []string `json:"roles"                   nullable:"false"`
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

type ProviderCredential struct {
	ID         uuid.UUID  `json:"id"          format:"uuid"`
	Provider   string     `json:"provider"`
	Name       string     `json:"name"`
	CreatedAt  time.Time  `json:"created_at"`
	VerifiedAt *time.Time `json:"verified_at"`
}

type ListedCredential struct {
	ProviderCredential
	RevokedAt *time.Time `json:"revoked_at"`
}
