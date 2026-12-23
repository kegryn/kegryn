package usage

import (
	"time"

	"github.com/google/uuid"
)

type Record struct {
	OrganizationID uuid.UUID
	Source         string
	Meter          string
	Quantity       int64
	Occurred       time.Time
}

type UsageEntry struct {
	ID              uuid.UUID `json:"id"                format:"uuid"`
	Meter           string    `json:"meter"                           enum:"runtime_second,authorization_token"`
	Quantity        int64     `json:"quantity"`
	UnitPriceMicros int64     `json:"unit_price_micros"`
	AmountMicros    int64     `json:"amount_micros"`
	OccurredAt      time.Time `json:"occurred_at"`
}
