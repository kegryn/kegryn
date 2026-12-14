package plans

import (
	"fmt"
	"regexp"
)

type CatalogConfig struct {
	StarterProductID string `env:"PADDLE_STARTER_PRODUCT_ID"`
	StarterPriceID   string `env:"PADDLE_STARTER_PRICE_ID"`
	GrowthProductID  string `env:"PADDLE_GROWTH_PRODUCT_ID"`
	GrowthPriceID    string `env:"PADDLE_GROWTH_PRICE_ID"`
}

type Mapping struct {
	ProductID string
	PriceID   string
}

type Catalog struct {
	mappings map[Code]Mapping
}

var productIDPattern = regexp.MustCompile(`^pro_[a-z0-9]{26}$`)
var priceIDPattern = regexp.MustCompile(`^pri_[a-z0-9]{26}$`)

func NewCatalog(cfg CatalogConfig) (*Catalog, error) {
	if !productIDPattern.MatchString(cfg.StarterProductID) || !productIDPattern.MatchString(cfg.GrowthProductID) {
		return nil, fmt.Errorf("invalid Paddle plan product ID")
	}
	if !priceIDPattern.MatchString(cfg.StarterPriceID) || !priceIDPattern.MatchString(cfg.GrowthPriceID) {
		return nil, fmt.Errorf("invalid Paddle plan price ID")
	}
	if cfg.StarterPriceID == cfg.GrowthPriceID {
		return nil, fmt.Errorf("Paddle plan price IDs must be distinct")
	}
	return &Catalog{mappings: map[Code]Mapping{
		Starter: {ProductID: cfg.StarterProductID, PriceID: cfg.StarterPriceID},
		Growth:  {ProductID: cfg.GrowthProductID, PriceID: cfg.GrowthPriceID},
	}}, nil
}

func (c *Catalog) Mapping(code Code) (Mapping, error) {
	mapping, ok := c.mappings[code]
	if !ok {
		return Mapping{}, fmt.Errorf("plan has no self-service subscription price")
	}
	return mapping, nil
}

// Resolve requires both identifiers to match a configured subscription price.
func (c *Catalog) Resolve(productID, priceID string) (Plan, error) {
	for code, mapping := range c.mappings {
		if mapping.ProductID == productID && mapping.PriceID == priceID {
			return Lookup(code)
		}
	}
	return Plan{}, fmt.Errorf("unrecognized Paddle subscription product and price")
}
