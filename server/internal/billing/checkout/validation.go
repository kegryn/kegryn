package checkout

import "github.com/kegryn/kegryn/server/internal/billing/plans"

func (r Request) priceID(catalog *plans.Catalog) (string, error) {
	mapping, err := catalog.Mapping(r.Plan)
	if err != nil {
		return "", ErrInvalidPlan
	}
	return mapping.PriceID, nil
}
