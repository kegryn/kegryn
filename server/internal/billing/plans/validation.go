package plans

import (
	"context"
	"errors"
	"fmt"
	"regexp"

	"github.com/kegryn/kegryn/server/internal/integrations/paddle"
)

var productIDPattern = regexp.MustCompile(`^pro_[a-z0-9]{26}$`)

var priceIDPattern = regexp.MustCompile(`^pri_[a-z0-9]{26}$`)

func (cfg CatalogConfig) Validate() error {
	if !productIDPattern.MatchString(cfg.StarterProductID) ||
		!productIDPattern.MatchString(cfg.GrowthProductID) {
		return fmt.Errorf("invalid Paddle plan product ID")
	}
	if !priceIDPattern.MatchString(cfg.StarterPriceID) || !priceIDPattern.MatchString(cfg.GrowthPriceID) {
		return fmt.Errorf("invalid Paddle plan price ID")
	}
	if !productIDPattern.MatchString(cfg.TopUpProductID) || !priceIDPattern.MatchString(cfg.TopUpPriceID) {
		return fmt.Errorf("invalid Paddle top-up mapping")
	}
	if !productIDPattern.MatchString(cfg.LineProductID) || !priceIDPattern.MatchString(cfg.LinePriceID) {
		return fmt.Errorf("invalid Paddle concurrency line mapping")
	}
	if cfg.LinePriceID == cfg.TopUpPriceID || cfg.LinePriceID == cfg.StarterPriceID ||
		cfg.LinePriceID == cfg.GrowthPriceID ||
		cfg.TopUpPriceID == cfg.GrowthPriceID ||
		cfg.TopUpPriceID == cfg.StarterPriceID ||
		cfg.StarterPriceID == cfg.GrowthPriceID {
		return fmt.Errorf("Paddle plan price IDs must be distinct")
	}
	return nil
}

func (c *Catalog) LinePrice() paddle.PriceSpec {
	return paddle.PriceSpec{
		ProductID: c.Line.ProductID,
		PriceID:   c.Line.PriceID,
		UnitCents: LinePriceMicros / 10000,
		Minimum:   1,
		Maximum:   MaxExtraLines,
		Monthly:   true,
	}
}

func (c *Catalog) ValidatePrices(ctx context.Context, client *paddle.Client) error {
	prices := []paddle.PriceSpec{
		c.LinePrice(),
		{
			ProductID: c.TopUp.ProductID,
			PriceID:   c.TopUp.PriceID,
			UnitCents: 100,
			Minimum:   int(MinimumTopUpMicros / 1_000_000),
			Maximum:   MaximumTopUpUSD,
		},
	}
	for _, code := range []Code{Starter, Growth} {
		plan, err := Lookup(code)
		if err != nil {
			return err
		}
		mapping := c.mappings[code]
		prices = append(prices, paddle.PriceSpec{
			ProductID: mapping.ProductID,
			PriceID:   mapping.PriceID,
			UnitCents: plan.MonthlyPriceMicros / 10000,
			Minimum:   1,
			Maximum:   1,
			Monthly:   true,
		})
	}
	var failures []error
	for _, price := range prices {
		if err := client.ValidatePrice(ctx, price); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}
