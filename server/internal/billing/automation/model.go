package automation

import "errors"

var ErrSettings = errors.New("invalid wallet settings")
var ErrSubscription = errors.New("automatic recharge requires an active Paddle subscription")

type Settings struct {
	AutoRecharge  bool  `json:"auto_recharge"`
	Threshold     int64 `json:"threshold_micros"`
	Amount        int64 `json:"recharge_micros"`
	RechargeLimit int64 `json:"recharge_limit_micros"`
	UsageLimit    int64 `json:"usage_limit_micros"`
}

type Snapshot struct {
	Settings
	Monthly        int64  `json:"monthly_micros"`
	Prepaid        int64  `json:"prepaid_micros"`
	Spent          int64  `json:"spent_micros"`
	Held           int64  `json:"held_micros"`
	Low            bool   `json:"low_balance"`
	Mismatch       bool   `json:"ledger_mismatch"`
	Blocked        bool   `json:"spending_blocked"`
	PrepaidDebt    int64  `json:"prepaid_debt_micros"`
	MonthlyDebt    int64  `json:"monthly_debt_micros"`
	RechargeStatus string `json:"last_recharge_status,omitempty"`
}
