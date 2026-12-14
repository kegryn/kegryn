package checkout

import (
	"errors"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
)

var ErrInvalidPlan = errors.New("plan unavailable for checkout")

type Request struct {
	Plan plans.Code `json:"plan"`
}

var ErrInvalidTopUp = errors.New("invalid top-up amount or request ID")

type TopUpRequest struct {
	RequestID uuid.UUID `json:"request_id"`
	AmountUSD int64     `json:"amount_usd"`
}
