package users

import (
	"context"
	"errors"
	"testing"

	"github.com/kegryn/kegryn/server/internal/integrations/stytch"
)

type repositoryStub struct {
	issuer  string
	subject string
	profile Profile
	user    User
	err     error
}

func (r *repositoryStub) UpsertByIdentity(_ context.Context, issuer, subject string, profile Profile) (User, error) {
	r.issuer, r.subject, r.profile = issuer, subject, profile
	return r.user, r.err
}

func (r *repositoryStub) GetByIdentity(_ context.Context, issuer, subject string) (User, error) {
	r.issuer, r.subject = issuer, subject
	return r.user, r.err
}

type identityStub struct {
	profile stytch.UserProfile
	err     error
	userID  string
}

func (i *identityStub) GetUserProfile(_ context.Context, userID string) (stytch.UserProfile, error) {
	i.userID = userID
	return i.profile, i.err
}

func TestProvisionUsesVerifiedStytchIdentityAndProfile(t *testing.T) {
	name := "Kegryn User"
	avatar := "https://example.com/avatar.png"
	repository := &repositoryStub{user: User{Email: "user@example.com"}}
	identity := &identityStub{profile: stytch.UserProfile{
		UserID:        "stytch-user-123",
		Email:         "user@example.com",
		EmailVerified: true,
		FullName:      &name,
		AvatarURL:     &avatar,
	}}
	service := NewService(repository, identity)

	_, err := service.Provision(context.Background(), " stytch-user-123 ")
	if err != nil {
		t.Fatalf("Provision() error = %v", err)
	}
	if identity.userID != "stytch-user-123" {
		t.Fatalf("identity lookup user ID = %q", identity.userID)
	}
	if repository.issuer != IdentityIssuerStytch || repository.subject != "stytch-user-123" {
		t.Fatalf("unexpected identity key: %q/%q", repository.issuer, repository.subject)
	}
	if repository.profile.Email != "user@example.com" || !repository.profile.EmailVerified {
		t.Fatalf("unexpected persisted profile: %+v", repository.profile)
	}
}

func TestProvisionRejectsMismatchedIdentity(t *testing.T) {
	repository := &repositoryStub{}
	identity := &identityStub{profile: stytch.UserProfile{
		UserID: "another-user",
		Email:  "user@example.com",
	}}
	service := NewService(repository, identity)

	_, err := service.Provision(context.Background(), "stytch-user-123")
	if !errors.Is(err, ErrInvalidProfile) {
		t.Fatalf("Provision() error = %v, want ErrInvalidProfile", err)
	}
	if repository.subject != "" {
		t.Fatal("repository must not be called for a mismatched identity")
	}
}

func TestProvisionMapsEmailConflict(t *testing.T) {
	repository := &repositoryStub{err: ErrEmailConflict}
	identity := &identityStub{profile: stytch.UserProfile{
		UserID: "stytch-user-123",
		Email:  "user@example.com",
	}}
	service := NewService(repository, identity)

	_, err := service.Provision(context.Background(), "stytch-user-123")
	if !errors.Is(err, ErrEmailConflict) {
		t.Fatalf("Provision() error = %v, want ErrEmailConflict", err)
	}
}

func TestGetByIdentityDoesNotCallIdentityProvider(t *testing.T) {
	repository := &repositoryStub{user: User{Email: "user@example.com"}}
	identity := &identityStub{}
	service := NewService(repository, identity)

	_, err := service.GetByIdentity(context.Background(), "stytch-user-123")
	if err != nil {
		t.Fatalf("GetByIdentity() error = %v", err)
	}
	if identity.userID != "" {
		t.Fatal("GET identity resolution must not call Stytch or provision a user")
	}
	if repository.issuer != IdentityIssuerStytch || repository.subject != "stytch-user-123" {
		t.Fatalf("unexpected identity key: %q/%q", repository.issuer, repository.subject)
	}
}
