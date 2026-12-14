package plans

import "time"

type Code string

const (
	Developer  Code = "developer"
	Starter    Code = "starter"
	Growth     Code = "growth"
	Enterprise Code = "enterprise"
)

const (
	RuntimeSecondMicros      int64 = 500
	AuthorizationTokenMicros int64 = 1000
	MinimumTopUpMicros       int64 = 10000000
)

type Plan struct {
	Code                        Code
	MonthlyPriceMicros          int64
	MonthlyCreditMicros         int64
	ConcurrentCalls             int
	Seats                       int
	LogRetention                time.Duration
	MultiTrunkFailover          bool
	CustomAuthorizationPolicies bool
	AdvancedAuditGovernance     bool
	TraceExport                 bool
	CustomTerms                 bool
}
