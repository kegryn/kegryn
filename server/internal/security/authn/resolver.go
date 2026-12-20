package authn

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

var ErrInvalidCredential = errors.New("invalid credential")

type SessionResolver interface {
	Resolve(context.Context, string) (uuid.UUID, uuid.UUID, error)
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
	sessions           SessionResolver
	organizationTokens OrganizationTokenResolver
}

func NewResolver(s SessionResolver, t OrganizationTokenResolver) *Resolver {
	return &Resolver{
		sessions:           s,
		organizationTokens: t,
	}
}

func (r *Resolver) Resolve(
	ctx context.Context,
	credentialType CredentialType,
	token string,
) (Principal, error) {
	if token == "" {
		return Principal{}, ErrInvalidCredential
	}

	switch credentialType {
	case CredentialSession:
		return r.resolveSession(ctx, token)
	case CredentialOrganizationToken:
		return r.resolveOrganizationToken(ctx, token)
	default:
		return Principal{}, ErrInvalidCredential
	}
}

func (r *Resolver) resolveSession(ctx context.Context, token string) (Principal, error) {
	if r.sessions == nil {
		return Principal{}, ErrInvalidCredential
	}
	userID, credentialID, err := r.sessions.Resolve(ctx, token)
	if err != nil {
		return Principal{}, err
	}
	if userID == uuid.Nil || credentialID == uuid.Nil {
		return Principal{}, ErrInvalidCredential
	}
	return Principal{
		Subject: Subject{
			ID:   userID,
			Type: SubjectUser,
		},
		Credential: Credential{
			ID:   credentialID,
			Type: CredentialSession,
		},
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
		Subject: Subject{
			ID:   organizationToken.ID,
			Type: SubjectOrganizationToken,
		},
		Credential: Credential{
			ID:   organizationToken.ID,
			Type: CredentialOrganizationToken,
		},
		OrganizationID: organizationToken.OrganizationID,
		Scopes:         organizationToken.Scopes,
	}, nil
}
