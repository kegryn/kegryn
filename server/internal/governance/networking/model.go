package networking

import (
	"net/netip"
	"time"

	"github.com/google/uuid"
)

const (
	ActionAllow    = "allow"
	ActionDeny     = "deny"
	StatusActive   = "active"
	StatusDisabled = "disabled"
)

type NetworkPolicy struct {
	ID             uuid.UUID    `json:"id"              format:"uuid"`
	OrganizationID uuid.UUID    `json:"organization_id" format:"uuid"`
	Name           string       `json:"name"                          minLength:"1" maxLength:"128"`
	Action         string       `json:"action"                                                      enum:"allow,deny"`
	SourceCIDR     netip.Prefix `json:"source_cidr"     format:"cidr"`
	Status         string       `json:"status"                                                      enum:"active,disabled"`
	CreatedAt      time.Time    `json:"created_at"`
	UpdatedAt      time.Time    `json:"updated_at"`
}

// Policy is the existing name for a network policy.
type Policy = NetworkPolicy

type NetworkPolicyList struct {
	Policies []Policy `json:"network_policies" nullable:"false"`
}

type CreateRequest struct {
	Name       string `json:"name"        minLength:"1" maxLength:"128"`
	Action     string `json:"action"                                    enum:"allow,deny"`
	SourceCIDR string `json:"source_cidr"`
}

type UpdateRequest struct {
	Name       *string `json:"name,omitempty"        minLength:"1" maxLength:"128"`
	Action     *string `json:"action,omitempty"                                    enum:"allow,deny"`
	SourceCIDR *string `json:"source_cidr,omitempty"`
	Status     *string `json:"status,omitempty"                                    enum:"active,disabled"`
}
