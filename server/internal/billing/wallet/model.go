package wallet

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

var ErrInvalidUsage = errors.New("negative usage or cost exceeds int64 micros")

type MonthlyGrant struct {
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

type Usage struct {
	RuntimeSeconds      int64
	AuthorizationTokens int64
}

var ErrFunds = errors.New("insufficient available credit")
