package challenges

import (
	"errors"
	"time"
)

type Purpose string

type Delivery struct {
	TokenHash string
	Version   int64
	ExpiresAt time.Time
	Recipient string
	Purpose   Purpose
}

const (
	PurposeEmailLogin        Purpose = "email_login"
	PurposeEmailChange       Purpose = "email_change"
	PurposeEmailVerification Purpose = "email_verification"
	PurposePasswordRecovery  Purpose = "password_recovery"
)

const MaxAttempts = 5

var (
	ErrDelivery          = errors.New("verification delivery failed")
	ErrSuperseded        = errors.New("challenge no longer active")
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
