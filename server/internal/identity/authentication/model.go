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
	ErrDelivery = errors.New("verification delivery failed")
	ErrDenied   = errors.New("authentication rejected")
	ErrLimited  = errors.New("authentication rate exceeded")
)

type Command struct {
	Action      string `json:"-"`
	Version     int64
	Email       string
	Password    string
	Code        string
	Name        string
	RedirectURI string
}

type Result struct {
	State    string  `json:"state"`
	Version  int64   `json:"version"`
	Email    *string `json:"email,omitempty"`
	Exchange string  `json:"exchange,omitempty"`
	Recovery bool    `json:"recovery,omitempty"`
	Session  string  `json:"-"`
	delivery string
}
