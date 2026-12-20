package plans

import (
	"fmt"
	"regexp"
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
