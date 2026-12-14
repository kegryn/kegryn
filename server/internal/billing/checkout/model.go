package checkout

import (
	"errors"

	"github.com/kegryn/kegryn/server/internal/billing/plans"
)

var ErrInvalidPlan = errors.New("plan unavailable for checkout")

type Request struct {
	Plan plans.Code `json:"plan"`
}
