// Package actions exposes operator-registered, tenant-scoped HTTPS actions.
// Only the public name and description travel to the voice worker.
package actions

import (
	"crypto/sha256"
	"fmt"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/runtime/authorization"
)

const Prefix = "action."
const audience = "kegryn-external-action"

type receipt struct {
	ID    uuid.UUID `json:"invocation_id"`
	State string    `json:"state"`
}

var denied = authorization.ErrDenied

type connector struct {
	Organization uuid.UUID `json:"organization_id"`
	Name         string    `json:"name"`
	Description  string    `json:"description"`
	Region       string    `json:"region"`
	URL          string    `json:"url"`
	Secret       string    `json:"secret"`
}

// Changing destination, description or region requires an explicit new grant.
// Rotating the shared signing secret does not.
func (c connector) binding() string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(c.Region+"\x00"+c.URL+"\x00"+c.Description)))
}

type key struct {
	org  uuid.UUID
	name string
}

type permissionInput struct {
	Mode string `json:"mode"`
}

type decisionInput struct {
	Approved *bool `json:"approved"`
}

type Permission struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Region      string `json:"region"`
	Mode        string `json:"mode"`
}
