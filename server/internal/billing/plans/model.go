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

type PlanFeatures struct {
	MultiTrunkFailover      bool `json:"multi_trunk_failover"`
	PIIRedaction            bool `json:"pii_redaction"`
	BYOSAudio               bool `json:"byos_audio"`
	CustomTokenPolicies     bool `json:"custom_token_policies"`
	DedicatedInfrastructure bool `json:"dedicated_infrastructure"`
	PrivateNetworking       bool `json:"private_networking"`
	SSO                     bool `json:"sso"`
}

type Entitlements struct {
	Plan                     Code         `json:"plan"                       enum:"developer,starter,growth,enterprise"`
	ConcurrentCalls          int          `json:"concurrent_calls"`
	Seats                    int          `json:"seats"`
	MaxLogRetentionDays      int          `json:"max_log_retention_days"`
	RuntimeSecondMicros      int64        `json:"runtime_second_micros"`
	AuthorizationTokenMicros int64        `json:"authorization_token_micros"`
	Features                 PlanFeatures `json:"features"`
}

type PlanOffer struct {
	Plan                        Code         `json:"plan"                                      enum:"developer,starter,growth,enterprise"`
	Features                    PlanFeatures `json:"features"`
	CustomTerms                 bool         `json:"custom_terms,omitempty"`
	MinimumConcurrentCalls      int          `json:"minimum_concurrent_calls,omitempty"`
	ConcurrentCalls             int          `json:"concurrent_calls,omitempty"`
	Seats                       int          `json:"seats,omitempty"`
	MaxLogRetentionDays         int          `json:"max_log_retention_days,omitempty"`
	RuntimeSecondMicros         int64        `json:"runtime_second_micros,omitempty"`
	AuthorizationTokenMicros    int64        `json:"authorization_token_micros,omitempty"`
	MonthlyPriceMicros          *int64       `json:"monthly_price_micros,omitempty"`
	MonthlyCreditMicros         *int64       `json:"monthly_credit_micros,omitempty"`
	MinimumTopUpMicros          int64        `json:"minimum_top_up_micros,omitempty"`
	ExtraLineMonthlyPriceMicros int64        `json:"extra_line_monthly_price_micros,omitempty"`
	MaxExtraLines               int          `json:"max_extra_lines,omitempty"`
}

type PlanCatalog struct {
	Currency string      `json:"currency" enum:"USD"`
	Plans    []PlanOffer `json:"plans"               nullable:"false"`
}
