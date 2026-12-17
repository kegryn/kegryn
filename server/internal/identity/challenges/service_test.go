package challenges

import (
	"bytes"
	"errors"
	"testing"
	"time"
)

const testFlow = "0123456789abcdef0123456789abcdef"

func newTestService(t *testing.T) *Service {
	t.Helper()
	s, err := NewService(bytes.Repeat([]byte{1}, 32))
	if err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return time.Unix(1000, 0).UTC() }
	return s
}

func TestChallengeBindingAndConsumption(t *testing.T) {
	s := newTestService(t)
	c, code, err := s.Issue(testFlow, 3, PurposeEmailLogin)
	if err != nil || !validCode(code) {
		t.Fatalf("issue failed: %v", err)
	}
	if _, err := s.Check(c, testFlow, 4, PurposeEmailLogin, code); !errors.Is(err, ErrInvalidChallenge) {
		t.Fatalf("stale flow version accepted: %v", err)
	}
	if _, err := s.Check(c, testFlow, 3, PurposePasswordRecovery, code); !errors.Is(err, ErrInvalidChallenge) {
		t.Fatalf("wrong purpose accepted: %v", err)
	}
	next, err := s.Check(c, testFlow, 3, PurposeEmailLogin, code)
	if err != nil || next.ConsumedAt == nil || next.Version != 2 {
		t.Fatalf("valid code rejected: %v", err)
	}
	if _, err := s.Check(next, testFlow, 3, PurposeEmailLogin, code); !errors.Is(err, ErrConsumed) {
		t.Fatalf("consumed challenge accepted: %v", err)
	}
}

func TestChallengeAttemptLimitAndExpiry(t *testing.T) {
	s := newTestService(t)
	c, code, err := s.Issue(testFlow, 1, PurposeEmailVerification)
	if err != nil {
		t.Fatal(err)
	}
	wrong := "000000"
	if wrong == code {
		wrong = "111111"
	}
	for i := 0; i < MaxAttempts; i++ {
		c, err = s.Check(c, testFlow, 1, PurposeEmailVerification, wrong)
		if !errors.Is(err, ErrInvalidCode) || c.Attempts != i+1 || c.Version != int64(i+2) {
			t.Fatalf("failed attempt not counted: %v", err)
		}
	}
	if _, err := s.Check(c, testFlow, 1, PurposeEmailVerification, code); !errors.Is(err, ErrAttemptsExhausted) {
		t.Fatalf("exhausted challenge accepted: %v", err)
	}
	fresh, freshCode, err := s.Issue(testFlow, 1, PurposeEmailVerification)
	if err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return fresh.ExpiresAt }
	if _, err := s.Check(fresh, testFlow, 1, PurposeEmailVerification, freshCode); !errors.Is(err, ErrExpired) {
		t.Fatalf("expired challenge accepted: %v", err)
	}
}
