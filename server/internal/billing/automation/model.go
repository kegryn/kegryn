package automation

import "errors"

var ErrSettings = errors.New("invalid wallet settings")

var ErrSubscription = errors.New("automatic recharge requires an active Paddle subscription")

type RechargeSettings struct {
	AutoRecharge  bool  `json:"auto_recharge"`
	Threshold     int64 `json:"threshold_micros"`
	Amount        int64 `json:"recharge_micros"`
	RechargeLimit int64 `json:"recharge_limit_micros"`
}

type Limits struct {
	Daily    int64 `json:"daily_limit_micros"`
	Monthly  int64 `json:"monthly_limit_micros"`
	Duration int32 `json:"max_call_seconds"`
}

type LimitsPatch struct {
	Daily    *int64 `json:"daily_limit_micros,omitempty"   minimum:"0"`
	Monthly  *int64 `json:"monthly_limit_micros,omitempty" minimum:"0"`
	Duration *int32 `json:"max_call_seconds,omitempty"     minimum:"0" maximum:"86400"`
}

func (p LimitsPatch) valid() bool {
	return (p.Daily == nil || *p.Daily >= 0) &&
		(p.Monthly == nil || *p.Monthly >= 0) &&
		(p.Duration == nil || (*p.Duration >= 0 && *p.Duration <= 86400))
}
