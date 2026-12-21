package accounts

import (
	"errors"
)

var ErrConflict = errors.New("billing account already has a checkout, subscription or different customer")

type BillingLink struct {
	URL string `json:"url" format:"uri"`
}
