package authentication

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"
)

const (
	flowTTL        = 15 * time.Minute
	flowTokenBytes = 32
	flowIDBytes    = 16
)

type Service struct {
	repo Repository
	now  func() time.Time
}

func NewService(repo Repository) (*Service, error) {
	if repo == nil {
		return nil, fmt.Errorf("authentication repository is required")
	}
	return &Service{repo: repo, now: time.Now}, nil
}

// Start returns the opaque flow token once. The caller owns cookie delivery.
func (s *Service) Start(ctx context.Context) (string, Flow, error) {
	token, err := randomHex(flowTokenBytes)
	if err != nil {
		return "", Flow{}, err
	}
	id, err := randomHex(flowIDBytes)
	if err != nil {
		return "", Flow{}, err
	}
	now := s.now().UTC()
	flow := Flow{
		ID:        id,
		State:     StateIdentify,
		Version:   1,
		CreatedAt: now,
		ExpiresAt: now.Add(flowTTL),
	}
	if err := s.repo.Create(ctx, digest(token), flow); err != nil {
		return "", Flow{}, err
	}
	return token, flow, nil
}

func (s *Service) Get(ctx context.Context, token string) (Flow, error) {
	key, err := tokenDigest(token)
	if err != nil {
		return Flow{}, err
	}
	flow, err := s.repo.Get(ctx, key)
	if err != nil {
		return Flow{}, err
	}
	if err := flow.active(s.now()); err != nil {
		return Flow{}, err
	}
	return flow, nil
}

// Identify does not look up account existence. Authentication methods are
// selected without exposing whether an email address belongs to a user.
func (s *Service) Identify(ctx context.Context, token, identifier string) (Flow, error) {
	return s.transition(ctx, token, func(f Flow, now time.Time) (Flow, error) {
		return f.identify(identifier, now)
	})
}

func (s *Service) SelectMethod(ctx context.Context, token string, method Method) (Flow, error) {
	return s.transition(ctx, token, func(f Flow, now time.Time) (Flow, error) {
		return f.selectMethod(method, now)
	})
}

func (s *Service) Cancel(ctx context.Context, token string) error {
	_, err := s.transition(ctx, token, func(f Flow, now time.Time) (Flow, error) {
		return f.cancel(now)
	})
	return err
}

func (s *Service) transition(ctx context.Context, token string, apply func(Flow, time.Time) (Flow, error)) (Flow, error) {
	key, err := tokenDigest(token)
	if err != nil {
		return Flow{}, err
	}
	current, err := s.repo.Get(ctx, key)
	if err != nil {
		return Flow{}, err
	}
	next, err := apply(current, s.now().UTC())
	if err != nil {
		return Flow{}, err
	}
	if err := s.repo.Replace(ctx, key, current.Version, next); err != nil {
		return Flow{}, err
	}
	return next, nil
}

func tokenDigest(token string) (string, error) {
	if len(token) != 2*flowTokenBytes {
		return "", ErrInvalidFlow
	}
	raw, err := hex.DecodeString(token)
	if err != nil || len(raw) != flowTokenBytes {
		return "", ErrInvalidFlow
	}
	// Reject alternate spellings of the same opaque token.
	if hex.EncodeToString(raw) != token {
		return "", ErrInvalidFlow
	}
	return digest(token), nil
}

func digest(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func randomHex(size int) (string, error) {
	value := make([]byte, size)
	if _, err := rand.Read(value); err != nil {
		return "", fmt.Errorf("generate authentication token: %w", err)
	}
	return hex.EncodeToString(value), nil
}
