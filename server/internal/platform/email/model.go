// Package email owns transactional email rendering and durable delivery.
package email

import (
	"time"

	"github.com/google/uuid"
)

const (
	TemplateAccountDeletion        = "account-deletion"
	TemplateOrganizationInvitation = "organization-invitation"
	TemplateRuntimeUnavailable     = "runtime-unavailable"
	TemplateSecurityAlert          = "security-alert"
	TemplateStorageUnavailable     = "storage-unavailable"
	TemplateWebhookDisabled        = "webhook-disabled"
)

// Embed Data to preserve the flat JSON layout during rolling deployments.
type deliveryPayload struct {
	Subject string `json:"subject"`
	Data
}

type Data struct {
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
