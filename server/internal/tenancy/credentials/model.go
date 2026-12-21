package credentials

import (
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/pkg/listquery"
)

// Credential is an organization-owned API credential. The secret itself is
// never persisted; only its hash and a non-secret prefix are retained.
type Credential struct {
	ID             uuid.UUID  `json:"ID"             format:"uuid"`
	OrganizationID uuid.UUID  `json:"OrganizationID" format:"uuid"`
	CreatedBy      *uuid.UUID `json:"CreatedBy"      format:"uuid" nullable:"true"`
	Name           string     `json:"Name"`
	Description    *string    `json:"Description"                  nullable:"true"`
	TokenPrefix    string     `json:"TokenPrefix"`
	Scopes         []string   `json:"Scopes"`
	LastUsedAt     *time.Time `json:"LastUsedAt"                   nullable:"true"`
	LastUsedIP     string     `json:"LastUsedIP"`
	ExpiresAt      *time.Time `json:"ExpiresAt"                    nullable:"true"`
	DisabledAt     *time.Time `json:"DisabledAt"                   nullable:"true"`
	CreatedAt      time.Time  `json:"CreatedAt"`
	UpdatedAt      time.Time  `json:"UpdatedAt"`
}

// CreateInput contains the caller-controlled fields for creating a credential.
type CreateInput struct {
	OrganizationID uuid.UUID
	CreatedBy      uuid.UUID
	Name           string
	Description    *string
	Scopes         []string
	ExpiresAt      *time.Time
}

// UpdateInput contains fields that may be changed on an existing credential.
type UpdateInput struct {
	ID             uuid.UUID
	OrganizationID uuid.UUID
	Name           *string
	Description    *string
	Scopes         *[]string
	ExpiresAt      *time.Time
}

// CreatedCredential is returned at creation time because the plaintext token
// is only available once. It must not be persisted or logged.
type CreatedCredential struct {
	Credential Credential `json:"Credential"`
	Token      string     `json:"Token"`
}

type CreateAPICredential struct {
	Name        string     `json:"name"                  minLength:"1" maxLength:"100"`
	Description *string    `json:"description,omitempty"`
	Scopes      []string   `json:"scopes"                                              nullable:"false" uniqueItems:"true"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
}

type UpdateAPICredential struct {
	Name        *string    `json:"name,omitempty"`
	Description *string    `json:"description,omitempty"`
	Scopes      *[]string  `json:"scopes,omitempty"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
}

var ErrInvalidInput = errors.New("invalid credential input")

var ErrInvalidToken = errors.New("invalid organization token")

type ListRequest struct {
	listquery.Page
	Disabled *bool
}
