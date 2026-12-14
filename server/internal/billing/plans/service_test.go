package plans

import (
	"strings"
	"testing"
)

func TestCatalog(t *testing.T) {
	a, b := strings.Repeat("a", 26), strings.Repeat("b", 26)
	cfg := CatalogConfig{
		StarterProductID: "pro_" + a,
		StarterPriceID:   "pri_" + a,
		GrowthProductID:  "pro_" + b,
		GrowthPriceID:    "pri_" + b,
	}
	c, err := NewCatalog(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for code, credit := range map[Code]int64{Starter: 50_000_000, Growth: 220_000_000} {
		m, err := c.Mapping(code)
		if err != nil {
			t.Fatal(err)
		}
		p, err := c.Resolve(m.ProductID, m.PriceID)
		if err != nil || p.Code != code || p.MonthlyCreditMicros != credit {
			t.Fatalf("%s: %+v %v", code, p, err)
		}
	}
	if _, err := c.Resolve(cfg.StarterProductID, cfg.GrowthPriceID); err == nil {
		t.Fatal("accepted mismatched product and price")
	}
	for _, code := range []Code{Developer, Enterprise} {
		if _, err := c.Mapping(code); err == nil {
			t.Fatalf("unexpected price for %s", code)
		}
	}
	cfg.GrowthPriceID = cfg.StarterPriceID
	if _, err := NewCatalog(cfg); err == nil {
		t.Fatal("accepted duplicate price")
	}
}
