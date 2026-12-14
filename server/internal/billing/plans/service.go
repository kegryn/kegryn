package plans

import (
	"fmt"
	"time"
)

// Lookup returns a value copy of the commercial entitlement defaults.
// Enterprise requires an explicit contract before entitlements are assigned.
func Lookup(code Code) (Plan, error) {
	plan, err := terms(code)
	if err == nil && !plan.CustomTerms {
		plan.RuntimeSecondMicros = RuntimeSecondMicros
		plan.AuthorizationTokenMicros = AuthorizationTokenMicros
	}
	return plan, err
}

// Contract applies negotiated limits to the full feature set.
func Contract(calls, seats int, retention time.Duration, runtimeRate, tokenRate int64) Plan {
	plan, _ := terms(Growth)
	plan.Code = Enterprise
	plan.CustomTerms = true
	plan.MonthlyPriceMicros, plan.MonthlyCreditMicros = 0, 0
	plan.DedicatedInfrastructure, plan.PrivateNetworking, plan.SSO = true, true, true
	plan.ConcurrentCalls, plan.Seats, plan.LogRetention = calls, seats, retention
	plan.RuntimeSecondMicros, plan.AuthorizationTokenMicros = runtimeRate, tokenRate
	return plan
}

func terms(code Code) (Plan, error) {
	switch code {
	case Developer:
		return Plan{
			Code:            code,
			ConcurrentCalls: 2,
			Seats:           1,
			LogRetention:    24 * time.Hour,
		}, nil
	case Starter:
		return Plan{
			Code:                code,
			MonthlyPriceMicros:  49_000_000,
			MonthlyCreditMicros: 50_000_000,
			ConcurrentCalls:     10,
			Seats:               3,
			LogRetention:        7 * 24 * time.Hour,
			BYOSAudio:           true,
			MultiTrunkFailover:  true,
		}, nil
	case Growth:
		return Plan{
			Code:                        code,
			MonthlyPriceMicros:          199_000_000,
			MonthlyCreditMicros:         220_000_000,
			ConcurrentCalls:             50,
			Seats:                       10,
			LogRetention:                30 * 24 * time.Hour,
			BYOSAudio:                   true,
			MultiTrunkFailover:          true,
			CustomerManagedKMS:          true,
			CustomAuthorizationPolicies: true,
			AdvancedAuditGovernance:     true,
			TraceExport:                 true,
		}, nil
	case Enterprise:
		return Plan{
			Code:        code,
			CustomTerms: true,
		}, nil
	default:
		return Plan{}, fmt.Errorf("unknown billing plan")
	}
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
