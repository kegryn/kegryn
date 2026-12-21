package paddle

import (
	"context"
	"fmt"
	"strconv"

	sdk "github.com/PaddleHQ/paddle-go-sdk/v6"
)

type PriceSpec struct {
	ProductID string
	PriceID   string
	UnitCents int64
	Minimum   int
	Maximum   int
	Monthly   bool
}

func (c *Client) ValidatePrice(ctx context.Context, expected PriceSpec) error {
	price, err := c.GetPrice(ctx, &sdk.GetPriceRequest{PriceID: expected.PriceID, IncludeProduct: true})
	if err != nil {
		return fmt.Errorf("read Paddle price %s: %w", expected.PriceID, err)
	}
	if price == nil || price.ID != expected.PriceID || price.ProductID != expected.ProductID ||
		price.Product.ID != expected.ProductID || price.Product.Status != "active" ||
		price.Status != "active" || price.Type != "standard" {
		return fmt.Errorf("inactive or mismatched Paddle price or product for %s", expected.PriceID)
	}
	if price.UnitPrice.CurrencyCode != "USD" ||
		price.UnitPrice.Amount != strconv.FormatInt(expected.UnitCents, 10) ||
		price.TaxMode != sdk.TaxModeExternal ||
		price.TrialPeriod != nil ||
		len(price.UnitPriceOverrides) != 0 {
		return fmt.Errorf(
			"Paddle price %s must be %d USD cents, tax exclusive, without trials or overrides",
			expected.PriceID,
			expected.UnitCents,
		)
	}
	if price.Quantity.Minimum != expected.Minimum || price.Quantity.Maximum != expected.Maximum {
		return fmt.Errorf(
			"Paddle price %s requires quantity %d to %d",
			expected.PriceID,
			expected.Minimum,
			expected.Maximum,
		)
	}
	cycle := price.BillingCycle
	if (cycle != nil) != expected.Monthly ||
		cycle != nil && (cycle.Interval != "month" || cycle.Frequency != 1) {
		return fmt.Errorf("unexpected Paddle billing cycle for %s", expected.PriceID)
	}
	return nil
}
