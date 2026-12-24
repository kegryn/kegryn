package plans

import (
	"fmt"
	"time"
)

// Lookup returns a value copy of the commercial entitlement defaults.
// Sovereign requires an explicit contract before entitlements are assigned.
func Lookup(code Code) (Plan, error) {
	if code == Sovereign {
		return Plan{
			Code:        code,
			CustomTerms: true,
		}, nil
	}
	plan := Plan{
		Code:                     code,
		RuntimeSecondMicros:      RuntimeSecondMicros,
		AuthorizationTokenMicros: AuthorizationTokenMicros,
	}
	switch code {
	case Sandbox:
		plan.ConcurrentCalls = 5
		plan.Seats = 1
		plan.LogRetention = 24 * time.Hour
	case Core:
		plan.MonthlyPriceMicros = 99_000_000
		plan.MonthlyCreditMicros = 70_000_000
		plan.ConcurrentCalls = 15
		plan.Seats = 3
		plan.MaxExtraLines = CoreMaxExtraLines
		plan.LogRetention = 7 * 24 * time.Hour
	case Shield:
		plan.MonthlyPriceMicros = 499_000_000
		plan.MonthlyCreditMicros = 375_000_000
		plan.ConcurrentCalls = 50
		plan.Seats = 10
		plan.MaxExtraLines = MaxExtraLines
		plan.LogRetention = 30 * 24 * time.Hour
	default:
		return Plan{}, fmt.Errorf("unknown billing plan")
	}
	return withFeatures(plan), nil
}

// Contract applies negotiated terms only after an active contract is resolved.
func Contract(calls, seats int, retention time.Duration, runtimeRate, tokenRate int64) Plan {
	return withFeatures(Plan{
		Code:                     Sovereign,
		CustomTerms:              true,
		ConcurrentCalls:          calls,
		Seats:                    seats,
		LogRetention:             retention,
		RuntimeSecondMicros:      runtimeRate,
		AuthorizationTokenMicros: tokenRate,
	})
}

func withFeatures(plan Plan) Plan {
	switch plan.Code {
	case Sovereign:
		plan.BYOSAudio = true
		plan.MultiTrunkFailover = true
		plan.CustomAuthorizationPolicies = true
		plan.DedicatedInfrastructure = true
		plan.PrivateNetworking = true
		plan.SSO = true
	case Shield:
		plan.BYOSAudio = true
		plan.MultiTrunkFailover = true
		plan.CustomAuthorizationPolicies = true
	case Core:
		plan.BYOSAudio = true
		plan.MultiTrunkFailover = true
	}
	return plan
}

func NewCatalog(cfg CatalogConfig) (*Catalog, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &Catalog{
		Line: Mapping{
			ProductID: cfg.LineProductID,
			PriceID:   cfg.LinePriceID,
		},
		TopUp: Mapping{
			ProductID: cfg.TopUpProductID,
			PriceID:   cfg.TopUpPriceID,
		},
		mappings: map[Code]Mapping{
			Core: {
				ProductID: cfg.CoreProductID,
				PriceID:   cfg.CorePriceID,
			},
			Shield: {
				ProductID: cfg.ShieldProductID,
				PriceID:   cfg.ShieldPriceID,
			},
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
