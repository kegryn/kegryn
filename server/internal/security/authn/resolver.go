package authn

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/identity/users"
	"github.com/kegryn/kegryn/server/internal/security/bffidentity"
	"github.com/kegryn/kegryn/server/internal/tenancy/credentials"
)

var ErrInvalidCredential = errors.New("invalid credential")

type OrganizationToken struct {
	ID             uuid.UUID
	OrganizationID uuid.UUID
	Scopes         []string
}

type Resolver struct {
	assertions         *bffidentity.Verifier
	users              *users.Service
	organizationTokens *credentials.Service
}

func NewResolver(
	assertions *bffidentity.Verifier,
	users *users.Service,
	organizationTokens *credentials.Service,
) *Resolver {
	return &Resolver{
		assertions:         assertions,
		users:              users,
		organizationTokens: organizationTokens,
	}
}

func (r *Resolver) Resolve(ctx context.Context, input CredentialInput) (Principal, error) {
	if err := input.Validate(); err != nil {
		return Principal{}, err
	}

	switch input.Type {
	case CredentialBFFAssertion:
		return r.resolveBFFAssertion(ctx, input.Value)
	case CredentialOrganizationToken:
		return r.resolveOrganizationToken(ctx, input.Value)
	default:
		return Principal{}, ErrInvalidCredential
	}
}

func (r *Resolver) resolveBFFAssertion(ctx context.Context, token string) (Principal, error) {
	if r.assertions == nil || r.users == nil {
		return Principal{}, ErrInvalidCredential
	}

	claims, err := r.assertions.Verify(token)
	if err != nil {
		return Principal{}, ErrInvalidCredential
	}

	userID, err := r.users.ResolveBFFIdentity(
		ctx,
		claims.Issuer,
		claims.Subject,
		claims.Email,
		claims.Name,
	)
	if err != nil || userID == uuid.Nil {
		return Principal{}, ErrInvalidCredential
	}

	credentialID := uuid.NewSHA1(uuid.NameSpaceURL, []byte("kegryn:bff-session:"+claims.SessionID))
	return Principal{
		Subject:    Subject{ID: userID, Type: SubjectUser},
		Credential: Credential{ID: credentialID, Type: CredentialBFFAssertion},
		Assurance:  AssuranceUnknown,
	}, nil
}

func (r *Resolver) resolveOrganizationToken(ctx context.Context, token string) (Principal, error) {
	if r.organizationTokens == nil {
		return Principal{}, ErrInvalidCredential
	}

	organizationToken, err := r.organizationTokens.ResolveOrganizationToken(ctx, token)
	if err != nil {
		return Principal{}, ErrInvalidCredential
	}

	return Principal{
		Subject:        Subject{ID: organizationToken.ID, Type: SubjectOrganizationToken},
		Credential:     Credential{ID: organizationToken.ID, Type: CredentialOrganizationToken},
		OrganizationID: organizationToken.OrganizationID,
		Scopes:         organizationToken.Scopes,
		Assurance:      AssuranceUnknown,
	}, nil
}
