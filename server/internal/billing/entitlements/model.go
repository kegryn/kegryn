package entitlements

import (
	"errors"
	"time"

	"github.com/kegryn/kegryn/server/internal/billing/plans"
)

var (
	ErrDenied    = errors.New("organization disabled or contract required")
	ErrCallLimit = errors.New("organization concurrent call limit reached")
	ErrSeatLimit = errors.New("organization team seat limit reached")
)

type State struct {
	Enabled               bool
	Code                  plans.Code
	Status                string
	Start, End, PaidUntil *time.Time
}

func (s State) paid(now time.Time) bool {
	if s.Status != "active" || s.Start == nil || s.End == nil || s.PaidUntil == nil {
		return false
	}
	return !now.Before(*s.Start) && now.Before(*s.End) && s.PaidUntil.Equal(*s.End)
}
