package plans

import (
	"fmt"
	"time"
)

// Lookup returns a value copy of the commercial entitlement defaults.
// Enterprise requires an explicit contract before entitlements are assigned.
func Lookup(code Code) (Plan, error) {
	switch code {
	case Developer:
		return Plan{Code: code, ConcurrentCalls: 2, Seats: 1, LogRetention: 24 * time.Hour}, nil
	case Starter:
		return Plan{
			Code: code, MonthlyPriceMicros: 49000000, MonthlyCreditMicros: 50000000,
			ConcurrentCalls: 10, Seats: 3, LogRetention: 7 * 24 * time.Hour,
			MultiTrunkFailover: true,
		}, nil
	case Growth:
		return Plan{
			Code: code, MonthlyPriceMicros: 199000000, MonthlyCreditMicros: 220000000,
			ConcurrentCalls: 50, Seats: 10, LogRetention: 30 * 24 * time.Hour,
			MultiTrunkFailover: true, CustomAuthorizationPolicies: true,
			AdvancedAuditGovernance: true, TraceExport: true,
		}, nil
	case Enterprise:
		return Plan{Code: code, CustomTerms: true}, nil
	default:
		return Plan{}, fmt.Errorf("unknown billing plan")
	}
}
