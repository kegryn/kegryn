package wallet

import (
	"errors"
	"time"
)

var ErrInvalidUsage = errors.New("negative usage or cost exceeds int64 micros")

type Balance struct {
	Calls         int
	Now, Expires  time.Time
	MonthlyMicros int64
	PrepaidMicros int64
}

type Usage struct {
	RuntimeSeconds      int64
	AuthorizationTokens int64
}

var ErrFunds = errors.New("insufficient available credit")
