package authnresolver

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/identity/users"
	"github.com/kegryn/kegryn/server/internal/security/authn"
	"github.com/kegryn/kegryn/server/internal/security/bffidentity"
	"github.com/kegryn/kegryn/server/internal/tenancy/credentials"
)

var ErrInvalidCredential = errors.New("invalid credential")

type Resolver struct {
	assertions         *bffidentity.Verifier
	users              *users.Service
	organizationTokens *credentials.Service
}

func NewResolver(assertions *bffidentity.Verifier, users *users.Service, organizationTokens *credentials.Service) *Resolver {
	return &Resolver{assertions: assertions, users: users, organizationTokens: organizationTokens}
}

func (r *Resolver) Resolve(ctx context.Context, input authn.CredentialInput) (authn.Principal, error) {
	if err := input.Validate(); err != nil {
		return authn.Principal{}, err
	}
	switch input.Type {
	case authn.CredentialBFFAssertion:
		return r.resolveBFFAssertion(ctx, input.Value)
	case authn.CredentialOrganizationToken:
		return r.resolveOrganizationToken(ctx, input.Value)
	default:
		return authn.Principal{}, ErrInvalidCredential
	}
}

func (r *Resolver) resolveBFFAssertion(ctx context.Context, token string) (authn.Principal, error) {
	if r.assertions == nil || r.users == nil {
		return authn.Principal{}, ErrInvalidCredential
	}
	claims, err := r.assertions.Verify(token)
	if err != nil {
		return authn.Principal{}, ErrInvalidCredential
	}
	userID, err := r.users.ResolveBFFIdentity(ctx, claims.Issuer, claims.Subject, claims.Email, claims.Name)
	if err != nil || userID == uuid.Nil {
		return authn.Principal{}, ErrInvalidCredential
	}
	credentialID := uuid.NewSHA1(uuid.NameSpaceURL, []byte("kegryn:bff-session:"+claims.SessionID))
	return authn.Principal{
		Subject:    authn.Subject{ID: userID, Type: authn.SubjectUser},
		Credential: authn.Credential{ID: credentialID, Type: authn.CredentialBFFAssertion},
		Assurance:  authn.AssuranceUnknown,
	}, nil
}

func (r *Resolver) resolveOrganizationToken(ctx context.Context, token string) (authn.Principal, error) {
	if r.organizationTokens == nil {
		return authn.Principal{}, ErrInvalidCredential
	}
	organizationToken, err := r.organizationTokens.ResolveOrganizationToken(ctx, token)
	if err != nil {
		return authn.Principal{}, ErrInvalidCredential
	}
	return authn.Principal{
		Subject:        authn.Subject{ID: organizationToken.ID, Type: authn.SubjectOrganizationToken},
		Credential:     authn.Credential{ID: organizationToken.ID, Type: authn.CredentialOrganizationToken},
		OrganizationID: organizationToken.OrganizationID,
		Scopes:         organizationToken.Scopes,
		Assurance:      authn.AssuranceUnknown,
	}, nil
}
