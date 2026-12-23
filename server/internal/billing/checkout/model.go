package checkout

import (
	"errors"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
)

var ErrInvalidPlan = errors.New("plan unavailable for checkout")

type CheckoutRequest struct {
	Plan plans.Code `json:"plan" enum:"starter,growth"`
}

var ErrInvalidTopUp = errors.New("invalid top-up amount or request ID")

type TopUpRequest struct {
	RequestID uuid.UUID `json:"request_id" format:"uuid" doc:"Reuse the same UUID for retries of this top-up."`
	AmountUSD int64     `json:"amount_usd"                                                                     minimum:"10" maximum:"999999"`
}
