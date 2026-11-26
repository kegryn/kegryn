package auth

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/integrations/stytch"
)

type sessionVerifierStub struct {
	session stytch.Session
	err     error
}

func (s sessionVerifierStub) AuthenticateSession(context.Context, string) (stytch.Session, error) {
	return s.session, s.err
}

type identityRepositoryStub struct {
	user      User
	getErr    error
	provision User
	issuer    string
	subject   string
}

func (r *identityRepositoryStub) Provision(_ context.Context, issuer, subject string) (User, error) {
	r.issuer, r.subject = issuer, subject
	return r.provision, nil
}

func (r *identityRepositoryStub) Get(_ context.Context, issuer, subject string) (User, error) {
	r.issuer, r.subject = issuer, subject
	return r.user, r.getErr
}

func TestAuthenticateBuildsPrincipalFromVerifiedStytchSession(t *testing.T) {
	service := NewService(sessionVerifierStub{
		session: stytch.Session{UserID: "stytch-user-123", SessionID: "session-123"},
	}, nil)

	principal, err := service.Authenticate(context.Background(), "session.jwt")
	if err != nil {
		t.Fatalf("Authenticate() error = %v", err)
	}
	if principal.Issuer != IdentityIssuerStytch || principal.Subject != "stytch-user-123" {
		t.Fatalf("unexpected principal: %+v", principal)
	}
}

func TestMeReturnsIdentityWhenKegrynRecordIsNotProvisioned(t *testing.T) {
	repository := &identityRepositoryStub{getErr: ErrIdentityNotFound}
	service := NewService(nil, repository)

	response, err := service.Me(context.Background(), Principal{
		Issuer: IdentityIssuerStytch, Subject: "stytch-user-123",
	})
	if err != nil {
		t.Fatalf("Me() error = %v", err)
	}
	if !response.Identity.Authenticated || response.Identity.Subject != "stytch-user-123" {
		t.Fatalf("unexpected identity: %+v", response.Identity)
	}
	if response.User != nil {
		t.Fatalf("Me() user = %+v, want nil", response.User)
	}
}

func TestProvisionUsesAuthenticatedPrincipal(t *testing.T) {
	repository := &identityRepositoryStub{
		provision: User{ID: uuid.New()},
	}
	service := NewService(nil, repository)
	principal := Principal{Issuer: IdentityIssuerStytch, Subject: "stytch-user-123"}

	_, err := service.Provision(context.Background(), principal)
	if err != nil {
		t.Fatalf("Provision() error = %v", err)
	}
	if repository.issuer != principal.Issuer || repository.subject != principal.Subject {
		t.Fatalf("unexpected identity key: %q/%q", repository.issuer, repository.subject)
	}
}

func TestMePropagatesRepositoryErrors(t *testing.T) {
	repository := &identityRepositoryStub{getErr: errors.New("database unavailable")}
	service := NewService(nil, repository)

	_, err := service.Me(context.Background(), Principal{
		Issuer: IdentityIssuerStytch, Subject: "stytch-user-123",
	})
	if err == nil {
		t.Fatal("Me() error = nil, want repository error")
	}
}
