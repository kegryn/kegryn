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
	ExtraLines                                 int
	Contract                                   *plans.Plan
	Enabled                                    bool
	Code                                       plans.Code
	Status                                     string
	Start, End, PaidUntil, StopAt, FailedStart *time.Time
}

const renewalGrace = 24 * time.Hour

func (s State) paid(now time.Time) bool {
	if s.PaidUntil == nil || s.StopAt != nil && !now.Before(*s.StopAt) {
		return false
	}
	if s.Status != "active" && s.Status != "past_due" {
		return false
	}
	if !now.Before(*s.PaidUntil) {
		failed := s.Status == "past_due" || s.FailedStart != nil && s.FailedStart.Equal(*s.PaidUntil)
		return failed && now.Before(s.PaidUntil.Add(renewalGrace))
	}
	return s.Start != nil && s.End != nil && !now.Before(*s.Start) && s.PaidUntil.Equal(*s.End)
}
