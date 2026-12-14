package plans

import (
	"fmt"
	"time"
)

// Lookup returns a value copy of the commercial entitlement defaults.
// Enterprise requires an explicit contract before entitlements are assigned.
func Lookup(code Code) (Plan, error) {
	if code == Enterprise {
		return Plan{Code: code, CustomTerms: true}, nil
	}

	plan := Plan{
		Code:                     code,
		RuntimeSecondMicros:      RuntimeSecondMicros,
		AuthorizationTokenMicros: AuthorizationTokenMicros,
		MinimumTopUpMicros:       MinimumTopUpMicros,
		BYOCSIP:                  true,
		KYOK:                     true,
		CallBoundIdentity:        true,
		PIIRedaction:             true,
		AutoRecharge:             true,
	}

	switch code {
	case Developer:
		plan.ConcurrentCalls = 2
		plan.Seats = 1
		plan.LogRetention = 24 * time.Hour
	case Starter:
		plan.MonthlyPriceMicros = 49_000_000
		plan.MonthlyCreditMicros = 50_000_000
		plan.ConcurrentCalls = 10
		plan.Seats = 3
		plan.LogRetention = 7 * 24 * time.Hour
		plan.BYOSAudio = true
		plan.MultiTrunkFailover = true
	case Growth:
		plan.MonthlyPriceMicros = 199_000_000
		plan.MonthlyCreditMicros = 220_000_000
		plan.ConcurrentCalls = 50
		plan.Seats = 10
		plan.LogRetention = 30 * 24 * time.Hour
		plan.BYOSAudio = true
		plan.MultiTrunkFailover = true
		plan.CustomerManagedKMS = true
		plan.CustomAuthorizationPolicies = true
		plan.AdvancedAuditGovernance = true
		plan.TraceExport = true
	default:
		return Plan{}, fmt.Errorf("unknown billing plan")
	}

	return plan, nil
}

func NewCatalog(cfg CatalogConfig) (*Catalog, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &Catalog{
		TopUp: Mapping{ProductID: cfg.TopUpProductID, PriceID: cfg.TopUpPriceID},
		mappings: map[Code]Mapping{
			Starter: {ProductID: cfg.StarterProductID, PriceID: cfg.StarterPriceID},
			Growth:  {ProductID: cfg.GrowthProductID, PriceID: cfg.GrowthPriceID},
		},
	}, nil
}

func (c *Catalog) Mapping(code Code) (Mapping, error) {
	mapping, ok := c.mappings[code]
	if !ok {
		return Mapping{}, fmt.Errorf("plan has no self-service subscription price")
	}
	return mapping, nil
}

// Resolve requires both identifiers to match a configured subscription price.
func (c *Catalog) Resolve(productID, priceID string) (Plan, error) {
	for code, mapping := range c.mappings {
		if mapping.ProductID == productID && mapping.PriceID == priceID {
			return Lookup(code)
		}
	}
	return Plan{}, fmt.Errorf("unrecognized Paddle subscription product and price")
}
