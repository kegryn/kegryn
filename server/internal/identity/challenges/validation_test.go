package challenges

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestChallengeBinding(t *testing.T) {
	old := strings.Repeat("ab", 32)
	initial, err := NewKeys(old)
	if err != nil {
		t.Fatal(err)
	}
	rotated, err := NewKeys(strings.Repeat("cd", 32) + "," + old)
	if err != nil {
		t.Fatal(err)
	}
	flow := strings.Repeat("1", 32)
	challenge, code, err := initial.services[initial.active].Issue(flow, 7, PurposeEmailLogin)
	if err != nil || !validCode(code) {
		t.Fatal("invalid issuance")
	}
	verifier := rotated.services[initial.active]
	if verifier == nil || initial.active == rotated.active {
		t.Fatal("rotation lost verification key")
	}
	check := func(c Challenge, proof string, want error) Challenge {
		t.Helper()
		got, err := verifier.Check(c, c.FlowID, c.FlowVersion, c.Purpose, proof)
		if !errors.Is(err, want) {
			t.Fatalf("got %v, want %v", err, want)
		}
		return got
	}
	altered := challenge
	altered.FlowVersion++
	check(altered, code, ErrInvalidCode)
	altered = challenge
	altered.Purpose = PurposePasswordRecovery
	check(altered, code, ErrInvalidCode)
	altered = challenge
	altered.FlowID = strings.Repeat("2", 32)
	check(altered, code, ErrInvalidCode)
	exhausted := challenge
	for range MaxAttempts {
		exhausted = check(exhausted, "x", ErrInvalidCode)
	}
	check(exhausted, code, ErrAttemptsExhausted)
	consumed := check(challenge, code, nil)
	check(consumed, code, ErrConsumed)
	verifier.now = func() time.Time { return challenge.ExpiresAt }
	check(challenge, code, ErrExpired)
}
