package authentication

import (
	"errors"
	"time"

	"github.com/kegryn/kegryn/server/internal/identity/challenges"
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
	ErrInvalidMethod = errors.New("invalid authentication method")
	ErrDelivery      = errors.New("verification delivery failed")
	ErrDenied        = errors.New("authentication rejected")
	ErrLimited       = errors.New("authentication rate exceeded")
)

type Command struct {
	device   string
	Action   string
	Method   string
	Version  int64
	Email    string
	Password string
	Code     string
	Name     string
}

type AuthFlow struct {
	Method    *string   `json:"method,omitempty"    enum:"password,email_otp"`
	ExpiresAt time.Time `json:"expires_at,omitzero"`
	State     string    `json:"state"               enum:"identify,method,password,email_verification,registration,recovery,completed,cancelled"`
	Version   int64     `json:"version"`
	Email     *string   `json:"email,omitempty"`
	Recovery  bool      `json:"recovery,omitempty"`
	Session   string    `json:"-"`
	delivery  string
	purpose   challenges.Purpose
}

type DeliveryFailure struct {
	Error string   `json:"error" enum:"delivery_failed"`
	Flow  AuthFlow `json:"flow"`
}

type StartFlow struct {
	Email string `json:"email,omitempty"`
}

type FlowVersion struct {
	Version int64 `json:"version" minimum:"1"`
}

type IdentifyFlow struct {
	FlowVersion
	Email string `json:"email"`
}

type SelectMethod struct {
	FlowVersion
	Method string `json:"method" enum:"password,email_otp"`
}

type PasswordProof struct {
	FlowVersion
	Password string `json:"password" writeOnly:"true"`
}

type VerifyChallenge struct {
	FlowVersion
	Code string `json:"code" writeOnly:"true"`
}

type Registration struct {
	FlowVersion
	Name     string `json:"name"`
	Password string `json:"password,omitempty" writeOnly:"true"`
}
