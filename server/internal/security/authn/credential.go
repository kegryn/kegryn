package authn

import "github.com/google/uuid"

type CredentialType string

const (
	CredentialSession           CredentialType = "session"
	CredentialOrganizationToken CredentialType = "organization_token"
)

type Credential struct {
	ID   uuid.UUID
	Type CredentialType
}
