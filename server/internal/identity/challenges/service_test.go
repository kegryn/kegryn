package challenges

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestBindingAndRotation(t *testing.T) {
	old := strings.Repeat("ab", 32)
	first, err := NewKeys(old)
	if err != nil {
		t.Fatal(err)
	}
	rotated, err := NewKeys(strings.Repeat("cd", 32) + "," + old)
	if err != nil {
		t.Fatal(err)
	}
	id := strings.Repeat("e", 32)
	c, code, err := first.services[first.active].Issue(id, 2, PurposeEmailLogin)
	if err != nil || !validCode(code) {
		t.Fatal("issue")
	}
	s := rotated.services[first.active]
	if _, err = rotated.services[rotated.active].Check(c, id, 2, c.Purpose, code); !errors.Is(err, ErrInvalidCode) {
		t.Fatal("wrong key")
	}
	if _, err = s.Check(c, id, 3, c.Purpose, code); !errors.Is(err, ErrInvalidChallenge) {
		t.Fatal("version")
	}
	if _, err = s.Check(c, id, 2, PurposePasswordRecovery, code); !errors.Is(err, ErrInvalidChallenge) {
		t.Fatal("purpose")
	}
	used, err := s.Check(c, id, 2, c.Purpose, code)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Check(used, id, 2, c.Purpose, code); !errors.Is(err, ErrConsumed) {
		t.Fatal("replay")
	}
	s.now = func() time.Time { return c.ExpiresAt }
	if _, err = s.Check(c, id, 2, c.Purpose, code); !errors.Is(err, ErrExpired) {
		t.Fatal("expiry")
	}
}
