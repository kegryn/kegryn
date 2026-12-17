package authentication

import (
	"errors"
	"time"
)

type State string

const (
	StateIdentify          State = "identify"
	StateMethod            State = "method"
	StatePassword          State = "password"
	StateEmailVerification State = "email_verification"
	StateCancelled         State = "cancelled"
)

type Method string

const (
	MethodPassword Method = "password"
	MethodEmailOTP Method = "email_otp"
)

var (
	ErrInvalidFlow       = errors.New("invalid authentication flow")
	ErrExpiredFlow       = errors.New("authentication flow expired")
	ErrInvalidTransition = errors.New("invalid authentication transition")
	ErrInvalidIdentifier = errors.New("invalid authentication identifier")
	ErrInvalidMethod     = errors.New("invalid authentication method")
	ErrConflict          = errors.New("authentication flow changed")
)

// Flow is an unauthenticated transaction, not an authenticated session.
// Version fences concurrent transitions and challenges issued for earlier states.
type Flow struct {
	ID         string
	Identifier string
	State      State
	Method     Method
	Version    int64
	CreatedAt  time.Time
	ExpiresAt  time.Time
}

func (f Flow) active(now time.Time) error {
	if f.ID == "" || f.Version < 1 || f.State == StateCancelled {
		return ErrInvalidFlow
	}
	if !now.Before(f.ExpiresAt) {
		return ErrExpiredFlow
	}
	return nil
}

func (f Flow) identify(identifier string, now time.Time) (Flow, error) {
	if err := f.active(now); err != nil {
		return Flow{}, err
	}
	if f.State != StateIdentify && f.State != StateMethod &&
		f.State != StatePassword && f.State != StateEmailVerification {
		return Flow{}, ErrInvalidTransition
	}
	email, err := validateEmail(identifier)
	if err != nil {
		return Flow{}, err
	}
	f.Identifier = email
	f.State = StateMethod
	f.Method = ""
	f.Version++
	return f, nil
}

func (f Flow) selectMethod(method Method, now time.Time) (Flow, error) {
	if err := f.active(now); err != nil {
		return Flow{}, err
	}
	if f.Identifier == "" || (f.State != StateMethod &&
		f.State != StatePassword && f.State != StateEmailVerification) {
		return Flow{}, ErrInvalidTransition
	}
	switch method {
	case MethodPassword:
		f.State = StatePassword
	case MethodEmailOTP:
		f.State = StateEmailVerification
	default:
		return Flow{}, ErrInvalidMethod
	}
	f.Method = method
	f.Version++
	return f, nil
}

func (f Flow) cancel(now time.Time) (Flow, error) {
	if err := f.active(now); err != nil {
		return Flow{}, err
	}
	f.State = StateCancelled
	f.Identifier = ""
	f.Method = ""
	f.Version++
	return f, nil
}
