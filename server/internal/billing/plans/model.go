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
	MaxExtraLines                  = 7
	MaximumTopUpUSD                = 999999
	LinePriceMicros          int64 = 5_000_000
	RuntimeSecondMicros      int64 = 500
	AuthorizationTokenMicros int64 = 1_000
	MinimumTopUpMicros       int64 = 10_000_000
)

type Plan struct {
	RuntimeSecondMicros         int64
	AuthorizationTokenMicros    int64
	DedicatedInfrastructure     bool
	PrivateNetworking           bool
	SSO                         bool
	Code                        Code
	MonthlyPriceMicros          int64
	MonthlyCreditMicros         int64
	ConcurrentCalls             int
	Seats                       int
	LogRetention                time.Duration
	PIIRedaction                bool
	BYOSAudio                   bool
	MultiTrunkFailover          bool
	CustomAuthorizationPolicies bool
	CustomTerms                 bool
}

type CatalogConfig struct {
	LineProductID    string `env:"PADDLE_LINE_PRODUCT_ID"`
	LinePriceID      string `env:"PADDLE_LINE_PRICE_ID"`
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
	Line     Mapping
	TopUp    Mapping
	mappings map[Code]Mapping
}
