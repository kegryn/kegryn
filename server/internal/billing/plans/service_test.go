package plans

import (
	"strings"
	"testing"
	"time"
)

func TestCatalog(t *testing.T) {
	a, b := strings.Repeat("a", 26), strings.Repeat("b", 26)
	cfg := CatalogConfig{
		TopUpProductID:   "pro_" + strings.Repeat("c", 26),
		TopUpPriceID:     "pri_" + strings.Repeat("c", 26),
		StarterProductID: "pro_" + a,
		StarterPriceID:   "pri_" + a,
		GrowthProductID:  "pro_" + b,
		GrowthPriceID:    "pri_" + b,
	}
	c, err := NewCatalog(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []Code{Starter, Growth} {
		m, err := c.Mapping(code)
		if err != nil {
			t.Fatal(err)
		}
		p, err := c.Resolve(m.ProductID, m.PriceID)
		if err != nil || p.Code != code {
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

func TestPlanTerms(t *testing.T) {
	for _, tc := range []struct {
		code               Code
		price, credits     int64
		calls, seats, days int
	}{
		{Developer, 0, 0, 2, 1, 1},
		{Starter, 49_000_000, 50_000_000, 10, 3, 7},
		{Growth, 199_000_000, 220_000_000, 50, 10, 30},
	} {
		t.Run(string(tc.code), func(t *testing.T) {
			p, err := Lookup(tc.code)
			if err != nil {
				t.Fatal(err)
			}
			if p.Code != tc.code || p.MonthlyPriceMicros != tc.price || p.MonthlyCreditMicros != tc.credits ||
				p.ConcurrentCalls != tc.calls || p.Seats != tc.seats || p.LogRetention != time.Duration(tc.days)*24*time.Hour {
				t.Fatalf("unexpected plan terms: %+v", p)
			}
			paid, growth := tc.code != Developer, tc.code == Growth
			if p.CustomTerms || p.MultiTrunkFailover != paid || p.BYOSAudio != paid ||
				p.CustomerManagedKMS != growth || p.CustomAuthorizationPolicies != growth ||
				p.AdvancedAuditGovernance != growth || p.TraceExport != growth {
				t.Fatalf("unexpected features: %+v", p)
			}
		})
	}
	enterprise, err := Lookup(Enterprise)
	if err != nil || !enterprise.CustomTerms {
		t.Fatalf("expected contract terms: %+v %v", enterprise, err)
	}
	if MinimumTopUpMicros != 10_000_000 || RuntimeSecondMicros*60 != 30_000 || AuthorizationTokenMicros != 1_000 {
		t.Fatal("unexpected self-service rates")
	}
}
