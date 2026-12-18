// Package email owns transactional email rendering and durable delivery.
package email

import (
	"time"

	"github.com/google/uuid"
)

const (
	TemplateVerifyEmail          = "verify-email"
	TemplateLoginCode            = "login-code"
	TemplateRecoveryCode         = "recovery-code"
	TemplateNewSignIn            = "new-sign-in"
	TemplatePasswordCreated      = "password-created"
	TemplatePasswordChanged      = "password-changed"
	TemplatePasswordReset        = "password-reset"
	TemplateEmailChanged         = "email-changed"
	TemplateAccountDisabled      = "account-disabled"
	TemplateInvitationAccepted   = "invitation-accepted"
	TemplateMemberRemoved        = "member-removed"
	TemplateRoleChanged          = "role-changed"
	TemplateOwnershipTransferred = "ownership-transferred"
	TemplateOrganizationDeleted  = "organization-deleted"
	TemplateRechargeFailed       = "recharge-failed"
	TemplateRechargeSuspended    = "recharge-suspended"
	TemplatePaymentFailed        = "payment-failed"

	TemplateAccountDeletion        = "account-deletion"
	TemplateOrganizationInvitation = "organization-invitation"
	TemplateRuntimeUnavailable     = "runtime-unavailable"
	TemplateSecurityAlert          = "security-alert"
	TemplateStorageUnavailable     = "storage-unavailable"
	TemplateWebhookDisabled        = "webhook-disabled"
)

type Body struct {
	Subject string
	HTML    string
}

var subjects = map[string]string{
	TemplateVerifyEmail:            "Verify your email address",
	TemplateLoginCode:              "Your Kegryn sign-in code",
	TemplateRecoveryCode:           "Your Kegryn password reset code",
	TemplateNewSignIn:              "New sign-in to Kegryn",
	TemplatePasswordCreated:        "A password was added to your account",
	TemplatePasswordChanged:        "Your Kegryn password changed",
	TemplatePasswordReset:          "Your Kegryn password was reset",
	TemplateEmailChanged:           "Your Kegryn email address changed",
	TemplateAccountDisabled:        "Your Kegryn account is disabled",
	TemplateInvitationAccepted:     "Your invitation was accepted",
	TemplateMemberRemoved:          "Your organization access ended",
	TemplateRoleChanged:            "Your organization role changed",
	TemplateOwnershipTransferred:   "Organization ownership changed",
	TemplateOrganizationDeleted:    "Your organization was deleted",
	TemplateRechargeFailed:         "Automatic recharge failed",
	TemplateRechargeSuspended:      "Automatic recharge is suspended",
	TemplatePaymentFailed:          "Your subscription payment failed",
	TemplateAccountDeletion:        "Your Kegryn account was deleted",
	TemplateSecurityAlert:          "Review your Kegryn security activity",
	TemplateOrganizationInvitation: "You’re invited to join an organization on Kegryn",
	TemplateRuntimeUnavailable:     "Your Kegryn runtime is unavailable",
	TemplateWebhookDisabled:        "Your Kegryn webhook was disabled",
	TemplateStorageUnavailable:     "Your Kegryn recording storage is unavailable",
}

// Embed Data to preserve the flat JSON layout during rolling deployments.
type deliveryPayload struct {
	Subject string `json:"subject"`
	Data
}

type Data struct {
	ConsoleURL   string     `json:"console_url,omitempty"`
	Device       string     `json:"device,omitempty"`
	AmountMicros *int64     `json:"amount_micros,omitempty"`
	ExpiresAt    time.Time  `json:"expires_at"`
	Organization string     `json:"organization,omitempty"`
	Inviter      string     `json:"inviter,omitempty"`
	Role         string     `json:"role,omitempty"`
	AcceptURL    string     `json:"accept_url,omitempty"`
	Name         string     `json:"name,omitempty"`
	DeletedAt    *time.Time `json:"deleted_at,omitempty"`
	Runtime      string     `json:"runtime,omitempty"`
	RuntimeURL   string     `json:"runtime_url,omitempty"`
	DetectedAt   *time.Time `json:"detected_at,omitempty"`
	Event        string     `json:"event,omitempty"`
	SecurityURL  string     `json:"security_url,omitempty"`
	Storage      string     `json:"storage,omitempty"`
	StorageURL   string     `json:"storage_url,omitempty"`
	EndpointName string     `json:"endpoint_name,omitempty"`
	DisabledAt   *time.Time `json:"disabled_at,omitempty"`
	Reason       string     `json:"reason,omitempty"`
	WebhookURL   string     `json:"webhook_url,omitempty"`
}

type Request struct {
	Subject         string
	To              string
	Template        string
	Data            Data
	CancellationKey *string
}

type Delivery struct {
	ID                    uuid.UUID
	To, Template, Payload string
	Attempts              int
	ExpiresAt             time.Time
}
