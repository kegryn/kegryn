package entitlements

import "time"

func (s State) paid(now time.Time) bool {
	if s.Status != "active" || s.Start == nil || s.End == nil || s.PaidUntil == nil {
		return false
	}
	return !now.Before(*s.Start) && now.Before(*s.End) && s.PaidUntil.Equal(*s.End)
}
