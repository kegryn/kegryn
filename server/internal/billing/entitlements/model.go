package entitlements

import (
	"errors"
	"time"

	"github.com/kegryn/kegryn/server/internal/billing/plans"
)

var ErrDenied = errors.New("organization disabled or contract required")

var ErrCallLimit = errors.New("organization concurrent call limit reached")
var ErrSeatLimit = errors.New("organization team seat limit reached")

type State struct {
	Enabled               bool
	Code                  plans.Code
	Status                string
	Start, End, PaidUntil *time.Time
}
