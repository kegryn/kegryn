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
	AuthorizationTokenMicros int64 = 1_000
	MinimumTopUpMicros       int64 = 10_000_000
)

type Plan struct {
	Code                        Code
	MonthlyPriceMicros          int64
	MonthlyCreditMicros         int64
	RuntimeSecondMicros         int64
	AuthorizationTokenMicros    int64
	MinimumTopUpMicros          int64
	ConcurrentCalls             int
	Seats                       int
	LogRetention                time.Duration
	BYOSAudio                   bool
	CustomerManagedKMS          bool
	MultiTrunkFailover          bool
	CustomAuthorizationPolicies bool
	AdvancedAuditGovernance     bool
	TraceExport                 bool
	BYOCSIP                     bool
	KYOK                        bool
	CallBoundIdentity           bool
	PIIRedaction                bool
	AutoRecharge                bool
	DedicatedInfrastructure     bool
	PrivateNetworking           bool
	SSO                         bool
	CustomTerms                 bool
}

type CatalogConfig struct {
	TopUpProductID   string `env:"PADDLE_TOPUP_PRODUCT_ID"`
	TopUpPriceID     string `env:"PADDLE_TOPUP_PRICE_ID"`
	StarterProductID string `env:"PADDLE_STARTER_PRODUCT_ID"`
	StarterPriceID   string `env:"PADDLE_STARTER_PRICE_ID"`
	GrowthProductID  string `env:"PADDLE_GROWTH_PRODUCT_ID"`
	GrowthPriceID    string `env:"PADDLE_GROWTH_PRICE_ID"`
}

type Mapping struct {
	ProductID string
	PriceID   string
}

type Catalog struct {
	TopUp    Mapping
	mappings map[Code]Mapping
}
