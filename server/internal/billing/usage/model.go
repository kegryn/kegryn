package usage

import (
	"time"

	"github.com/google/uuid"
)

type Record struct {
	OrganizationID uuid.UUID
	CallID         uuid.UUID
	Source         string
	Meter          string
	Quantity       int64
	Occurred       time.Time
}
