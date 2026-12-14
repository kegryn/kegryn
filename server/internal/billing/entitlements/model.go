package entitlements

import (
	"errors"
	"time"

	"github.com/kegryn/kegryn/server/internal/billing/plans"
)

var ErrDenied = errors.New("organization disabled or contract required")

type State struct {
	Enabled               bool
	Code                  plans.Code
	Status                string
	Start, End, PaidUntil *time.Time
}
