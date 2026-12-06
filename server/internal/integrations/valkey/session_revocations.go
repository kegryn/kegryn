package valkey

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	valkeygo "github.com/valkey-io/valkey-go"
)

const (
	sessionRevocationKeyPrefix = "kegryn:auth:revoked-session:"
	sessionRevocationTTL       = 60 * time.Second
)

var ErrInvalidSessionRevocation = errors.New("valkey: invalid session revocation")

type SessionRevocations struct {
	client valkeygo.Client
}

func (c *Client) NewSessionRevocations() (*SessionRevocations, error) {
	if c == nil || c.client == nil {
		return nil, ErrClientClosed
	}

	return &SessionRevocations{client: c.client}, nil
}

func (s *SessionRevocations) Revoke(ctx context.Context, issuer, sessionID string) error {
	if s == nil || s.client == nil {
		return ErrClientClosed
	}
	if ctx == nil || strings.TrimSpace(issuer) == "" || strings.TrimSpace(sessionID) == "" {
		return ErrInvalidSessionRevocation
	}

	key := sessionRevocationKey(issuer, sessionID)
	err := s.client.Do(
		ctx,
		s.client.B().Set().Key(key).Value("1").ExSeconds(int64(sessionRevocationTTL/time.Second)).Build(),
	).Error()
	if err != nil {
		return fmt.Errorf("valkey: revoke BFF session: %w", err)
	}

	return nil
}

func (s *SessionRevocations) IsRevoked(ctx context.Context, issuer, sessionID string) (bool, error) {
	if s == nil || s.client == nil {
		return false, ErrClientClosed
	}
	if ctx == nil || strings.TrimSpace(issuer) == "" || strings.TrimSpace(sessionID) == "" {
		return false, ErrInvalidSessionRevocation
	}

	count, err := s.client.Do(
		ctx,
		s.client.B().Exists().Key(sessionRevocationKey(issuer, sessionID)).Build(),
	).AsInt64()
	if err != nil {
		return false, fmt.Errorf("valkey: check BFF session revocation: %w", err)
	}

	return count > 0, nil
}

func sessionRevocationKey(issuer, sessionID string) string {
	digest := sha256.Sum256([]byte(issuer + "\x00" + sessionID))
	return sessionRevocationKeyPrefix + hex.EncodeToString(digest[:])
}
