package overview

import (
	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/billing/subscriptions"
	"github.com/kegryn/kegryn/server/internal/billing/wallet"
)

type BillingOverview struct {
	OrganizationID uuid.UUID                   `json:"organization_id" format:"uuid"`
	Currency       string                      `json:"currency"                      enum:"USD"`
	Entitlements   plans.Entitlements          `json:"entitlements"`
	Wallet         wallet.Snapshot             `json:"wallet"`
	Subscription   *subscriptions.Subscription `json:"subscription"`
}
