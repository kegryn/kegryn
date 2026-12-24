package subscriptions

import (
	"strconv"

	"github.com/kegryn/kegryn/server/internal/billing/plans"
)

func isLine(c *plans.Catalog, item Item) bool {
	return item.Price.ID == c.Line.PriceID && item.Price.Product == c.Line.ProductID
}

func hasLine(c *plans.Catalog, items []Item) bool {
	for _, item := range items {
		if isLine(c, item) {
			return true
		}
	}
	return false
}

func validLine(item Item) bool {
	cycle := item.Price.BillingCycle
	price := item.Price.UnitPrice
	return cycle != nil && cycle.Interval == "month" && cycle.Frequency == 1 &&
		price.Currency == "USD" && price.Amount == strconv.FormatInt(plans.LinePriceMicros/10000, 10) &&
		item.Quantity > 0 && item.Quantity <= plans.MaxExtraLines
}

// Paddle does not guarantee the base item comes before recurring add-ons.
func (d *Data) resolveItems(c *plans.Catalog) (plans.Plan, error) {
	if d.ID == "" || d.Customer == "" || len(d.Items) < 1 || len(d.Items) > 2 {
		return plans.Plan{}, ErrInvalid
	}
	d.ExtraLines = 0
	base := d.Items[0]
	if len(d.Items) == 2 {
		line := d.Items[1]
		if isLine(c, base) {
			base, line = line, base
		}
		if !isLine(c, line) || !validLine(line) || line.Proration != nil {
			return plans.Plan{}, ErrInvalid
		}
		d.ExtraLines = int32(line.Quantity)
	}
	p, err := c.Resolve(base.Price.Product, base.Price.ID)
	if err != nil || base.Quantity != 1 ||
		(d.ExtraLines > 0 && (p.MaxExtraLines == 0 || int(d.ExtraLines) > p.MaxExtraLines)) {
		return plans.Plan{}, ErrInvalid
	}
	d.Items = []Item{base}
	return p, nil
}
