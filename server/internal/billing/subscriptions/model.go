package subscriptions

import (
	"errors"
	"time"
)

var ErrUnbound = errors.New("pending or unknown Paddle subscription binding")
var ErrInvalid = errors.New("invalid Paddle subscription or billing period")

type Period struct {
	Start time.Time `json:"starts_at"`
	End   time.Time `json:"ends_at"`
}

type Item struct {
	Quantity int `json:"quantity"`
	Price    struct {
		BillingCycle *struct{} `json:"billing_cycle"`
		ID           string    `json:"id"`
		Product      string    `json:"product_id"`
	} `json:"price"`
}

type Data struct {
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
