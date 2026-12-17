package challenges

import (
	"errors"
	"time"
)

type Purpose string

const (
	PurposeEmailLogin        Purpose = "email_login"
	PurposeEmailVerification Purpose = "email_verification"
	PurposePasswordRecovery  Purpose = "password_recovery"
)

const MaxAttempts = 5

var (
	ErrInvalidChallenge  = errors.New("invalid authentication challenge")
	ErrInvalidCode       = errors.New("invalid verification code")
	ErrExpired           = errors.New("verification challenge expired")
	ErrConsumed          = errors.New("verification challenge consumed")
	ErrAttemptsExhausted = errors.New("verification attempts exhausted")
)

// Challenge stores only a keyed digest of the low-entropy code.
// FlowVersion binds the code to a specific authentication state.
type Challenge struct {
	ID          string
	FlowID      string
	FlowVersion int64
	Purpose     Purpose
	Digest      [32]byte
	Attempts    int
	Version     int64
	CreatedAt   time.Time
	ExpiresAt   time.Time
	ConsumedAt  *time.Time
}

func (p Purpose) valid() bool {
	switch p {
	case PurposeEmailLogin, PurposeEmailVerification, PurposePasswordRecovery:
		return true
	default:
		return false
	}
}
