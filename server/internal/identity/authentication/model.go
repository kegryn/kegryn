package authentication

import (
	"errors"
	"time"
)

const TTL = 15 * time.Minute

const (
	StateIdentify          = "identify"
	StateMethod            = "method"
	StatePassword          = "password"
	StateEmailVerification = "email_verification"
	StateRegistration      = "registration"
	StateRecovery          = "recovery"
	StateCompleted         = "completed"
	StateCancelled         = "cancelled"
)

var (
	ErrExpired       = errors.New("authentication flow expired")
	ErrConflict      = errors.New("authentication transition conflict")
	ErrForbidden     = errors.New("operation forbidden")
	ErrInvalidMethod = errors.New("invalid authentication method")
	ErrDelivery      = errors.New("verification delivery failed")
	ErrDenied        = errors.New("authentication rejected")
	ErrLimited       = errors.New("authentication rate exceeded")
)

type Command struct {
	Action      string `json:"-"`
	Method      string `json:"method,omitempty"`
	Version     int64
	Email       string
	Password    string
	Code        string
	Name        string
	RedirectURI string
}

type Result struct {
	Method    *string   `json:"method,omitempty"`
	ExpiresAt time.Time `json:"expires_at,omitzero"`
	State     string    `json:"state"`
	Version   int64     `json:"version"`
	Email     *string   `json:"email,omitempty"`
	Exchange  string    `json:"exchange,omitempty"`
	Recovery  bool      `json:"recovery,omitempty"`
	Session   string    `json:"-"`
	delivery  string
}
