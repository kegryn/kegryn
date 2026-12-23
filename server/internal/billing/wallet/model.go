package wallet

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

var ErrInvalidUsage = errors.New("negative usage or cost exceeds int64 micros")

type MonthlyGrant struct {
	LineQuantity   int32
	OrganizationID uuid.UUID
	TransactionID  string
	CustomerID     string
	TotalCents     int64
	IsUpgrade      bool
	SubscriptionID string
	PriceID        string
	Start          time.Time
	End            time.Time
	AmountMicros   int64
}

type Balance struct {
	Budget        *int64
	Now, Expires  time.Time
	MonthlyMicros int64
	PrepaidMicros int64
}

var ErrFunds = errors.New("insufficient available credit")

type Settings struct {
	AutoRecharge   bool  `json:"auto_recharge"`
	Threshold      int64 `json:"threshold_micros"`
	Amount         int64 `json:"recharge_micros"`
	RechargeLimit  int64 `json:"recharge_limit_micros"`
	MaxCallSeconds int32 `json:"max_call_seconds"`
	DailyLimit     int64 `json:"daily_limit_micros"`
	UsageLimit     int64 `json:"usage_limit_micros"`
}

type Snapshot struct {
	Settings
	Monthly        int64  `json:"monthly_micros"`
	Prepaid        int64  `json:"prepaid_micros"`
	DailySpent     int64  `json:"daily_spent_micros"`
	Spent          int64  `json:"spent_micros"`
	Held           int64  `json:"held_micros"`
	Low            bool   `json:"low_balance"`
	Mismatch       bool   `json:"ledger_mismatch"`
	Blocked        bool   `json:"spending_blocked"`
	PrepaidDebt    int64  `json:"prepaid_debt_micros"`
	MonthlyDebt    int64  `json:"monthly_debt_micros"`
	RechargeStatus string `json:"last_recharge_status,omitempty"`
}

type LedgerEntry struct {
	ID           uuid.UUID `json:"id"            format:"uuid"`
	Bucket       string    `json:"bucket"                      enum:"monthly,prepaid"`
	Kind         string    `json:"kind"                        enum:"topup,grant,usage,expiry,adjustment,refund"`
	AmountMicros int64     `json:"amount_micros"`
	CreatedAt    time.Time `json:"created_at"`
}
