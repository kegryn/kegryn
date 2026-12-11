package authn

import "github.com/google/uuid"

type CredentialType string

const (
	CredentialBFFAssertion      CredentialType = "bff_identity_assertion"
	CredentialOrganizationToken CredentialType = "organization_token"
)

type Credential struct {
	ID   uuid.UUID
	Type CredentialType
}
