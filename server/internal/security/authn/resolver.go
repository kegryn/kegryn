package authn

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/security/bffidentity"
)

var ErrInvalidCredential = errors.New("invalid credential")

type BFFAssertionVerifier interface {
	Verify(token string) (bffidentity.Claims, error)
}

type BFFIdentityUserResolver interface {
	ResolveBFFIdentity(ctx context.Context, issuer, subject, email, name string) (uuid.UUID, error)
}

type SessionRevocationChecker interface {
	IsRevoked(ctx context.Context, issuer, sessionID string) (bool, error)
}

type OrganizationTokenResolver interface {
	ResolveOrganizationToken(ctx context.Context, key string) (OrganizationToken, error)
}

type OrganizationToken struct {
	ID             uuid.UUID
	OrganizationID uuid.UUID
	Scopes         []string
}

type Resolver struct {
	assertions         BFFAssertionVerifier
	users              BFFIdentityUserResolver
	organizationTokens OrganizationTokenResolver
	sessionRevocations SessionRevocationChecker
}

func NewResolver(
	assertions BFFAssertionVerifier,
	users BFFIdentityUserResolver,
	organizationTokens OrganizationTokenResolver,
	sessionRevocations SessionRevocationChecker,
) *Resolver {
	return &Resolver{
		assertions:         assertions,
		users:              users,
		organizationTokens: organizationTokens,
		sessionRevocations: sessionRevocations,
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
	if r.assertions == nil || r.users == nil || r.sessionRevocations == nil {
		return Principal{}, ErrInvalidCredential
	}

	claims, err := r.assertions.Verify(token)
	if err != nil {
		return Principal{}, ErrInvalidCredential
	}

	revoked, err := r.sessionRevocations.IsRevoked(ctx, claims.Issuer, claims.SessionID)
	if err != nil || revoked {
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
