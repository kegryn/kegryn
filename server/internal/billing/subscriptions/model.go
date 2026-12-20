package subscriptions

import (
	"errors"
	"time"

	"github.com/kegryn/kegryn/server/internal/billing/plans"
)

var ErrPortal = errors.New("Paddle customer portal unavailable")

var ErrUnbound = errors.New("pending or unknown Paddle subscription binding")

var ErrInvalid = errors.New("invalid Paddle subscription or billing period")

type Period struct {
	Start time.Time `json:"starts_at"`
	End   time.Time `json:"ends_at"`
}

type BillingCycle struct {
	Interval  string `json:"interval"`
	Frequency int    `json:"frequency"`
}

type Item struct {
	Proration *Proration `json:"proration"`
	Quantity  int        `json:"quantity"`
	Price     struct {
		CustomData struct {
			RechargeID string `json:"kegryn_recharge_id"`
		} `json:"custom_data"`
		UnitPrice struct {
			Amount   string `json:"amount"`
			Currency string `json:"currency_code"`
		} `json:"unit_price"`
		BillingCycle *BillingCycle `json:"billing_cycle"`
		ID           string        `json:"id"`
		Product      string        `json:"product_id"`
	} `json:"price"`
}

type Data struct {
	ExtraLines int32            `json:"-"`
	Scheduled  *ScheduledChange `json:"scheduled_change"`
	Action     string           `json:"action"`
	Totals     struct {
		Total string `json:"total"`
	} `json:"totals"`
	Currency string `json:"currency_code"`
	Details  struct {
		Totals struct {
			Subtotal string `json:"subtotal"`
			Discount string `json:"discount"`
			Total    string `json:"total"`
			Credit   string `json:"credit"`
		} `json:"totals"`
	} `json:"details"`
	ID           string    `json:"id"`
	Customer     string    `json:"customer_id"`
	Subscription string    `json:"subscription_id"`
	Transaction  string    `json:"transaction_id"`
	Status       string    `json:"status"`
	Origin       string    `json:"origin"`
	Updated      time.Time `json:"updated_at"`
	Current      *Period   `json:"current_billing_period"`
	Paid         *Period   `json:"billing_period"`
	Items        []Item    `json:"items"`
}

var ErrConflict = errors.New("subscription cannot accept this change")

type LineRequest struct {
	ExtraLines *int `json:"extra_lines"`
}

type ChangeRequest struct {
	ExtraLines int        `json:"-"`
	Action     string     `json:"action"`
	Plan       plans.Code `json:"plan"`
}

type Proration struct {
	Rate   string `json:"rate"`
	Period Period `json:"billing_period"`
}

type ScheduledChange struct {
	Action string    `json:"action"`
	At     time.Time `json:"effective_at"`
}
