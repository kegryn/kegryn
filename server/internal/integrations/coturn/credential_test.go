package coturn

import (
	"errors"
	"testing"
	"time"
)

func TestNewClientRequiresSharedSecret(t *testing.T) {
	if _, err := NewClient(nil); !errors.Is(err, ErrMissingSharedSecret) {
		t.Fatalf("NewClient(nil) error = %v, want %v", err, ErrMissingSharedSecret)
	}
	if _, err := NewClient([]byte{}); !errors.Is(err, ErrMissingSharedSecret) {
		t.Fatalf("NewClient(empty) error = %v, want %v", err, ErrMissingSharedSecret)
	}
}

func TestGenerateCredential(t *testing.T) {
	now := time.Date(2023, time.November, 14, 22, 13, 20, 0, time.UTC)
	client, err := NewClient([]byte("shared-secret"))
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}
	client.now = func() time.Time { return now }

	credential, err := client.GenerateCredential(CredentialRequest{
		UserID: "user-123",
		TTL:    time.Minute,
	})
	if err != nil {
		t.Fatalf("GenerateCredential() error = %v", err)
	}

	if got, want := credential.Username, "1700000060:user-123"; got != want {
		t.Errorf("Username = %q, want %q", got, want)
	}
	if got, want := credential.Password, "w8XBE+euUbDo/k1ZxTRQNEvMLxY="; got != want {
		t.Errorf("Password = %q, want %q", got, want)
	}
	if want := time.Unix(1700000060, 0).UTC(); !credential.ExpiresAt.Equal(want) {
		t.Errorf("ExpiresAt = %s, want %s", credential.ExpiresAt, want)
	}
}

func TestGenerateCredentialRoundsExpiryUpToWholeSecond(t *testing.T) {
	now := time.Date(2023, time.November, 14, 22, 13, 20, 500_000_000, time.UTC)
	client, err := NewClient([]byte("shared-secret"))
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}
	client.now = func() time.Time { return now }

	credential, err := client.GenerateCredential(CredentialRequest{
		UserID: "user-123",
		TTL:    time.Second,
	})
	if err != nil {
		t.Fatalf("GenerateCredential() error = %v", err)
	}
	if got, want := credential.Username, "1700000002:user-123"; got != want {
		t.Errorf("Username = %q, want %q", got, want)
	}
}

func TestGenerateCredentialRejectsInvalidRequests(t *testing.T) {
	client, err := NewClient([]byte("shared-secret"))
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}

	tests := []struct {
		name    string
		request CredentialRequest
		wantErr error
	}{
		{name: "empty user ID", request: CredentialRequest{TTL: time.Minute}, wantErr: ErrInvalidUserID},
		{name: "user ID with delimiter", request: CredentialRequest{UserID: "tenant:user", TTL: time.Minute}, wantErr: ErrInvalidUserID},
		{name: "user ID with surrounding whitespace", request: CredentialRequest{UserID: " user ", TTL: time.Minute}, wantErr: ErrInvalidUserID},
		{name: "user ID with control character", request: CredentialRequest{UserID: "user\n123", TTL: time.Minute}, wantErr: ErrInvalidUserID},
		{name: "zero TTL", request: CredentialRequest{UserID: "user-123"}, wantErr: ErrInvalidTTL},
		{name: "negative TTL", request: CredentialRequest{UserID: "user-123", TTL: -time.Second}, wantErr: ErrInvalidTTL},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := client.GenerateCredential(test.request); !errors.Is(err, test.wantErr) {
				t.Fatalf("GenerateCredential() error = %v, want %v", err, test.wantErr)
			}
		})
	}
}

func TestGenerateCredentialRejectsNilClient(t *testing.T) {
	var client *Client
	_, err := client.GenerateCredential(CredentialRequest{
		UserID: "user-123",
		TTL:    time.Minute,
	})
	if !errors.Is(err, ErrMissingSharedSecret) {
		t.Fatalf("GenerateCredential() error = %v, want %v", err, ErrMissingSharedSecret)
	}
}

func TestNewClientCopiesSharedSecret(t *testing.T) {
	secret := []byte("shared-secret")
	client, err := NewClient(secret)
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}
	for i := range secret {
		secret[i] = 'x'
	}

	now := time.Unix(1700000000, 0).UTC()
	client.now = func() time.Time { return now }
	credential, err := client.GenerateCredential(CredentialRequest{
		UserID: "user-123",
		TTL:    time.Minute,
	})
	if err != nil {
		t.Fatalf("GenerateCredential() error = %v", err)
	}
	if got, want := credential.Password, "w8XBE+euUbDo/k1ZxTRQNEvMLxY="; got != want {
		t.Errorf("Password after caller secret mutation = %q, want %q", got, want)
	}
}
