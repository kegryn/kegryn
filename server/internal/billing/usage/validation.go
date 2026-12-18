package usage

import (
	"net/url"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/pgconv"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/pkg/listquery"
)

func usageParams(values url.Values, org uuid.UUID) (sqlc.ListBillingUsageParams, error) {
	page, err := listquery.ParsePage(values)
	if err != nil {
		return sqlc.ListBillingUsageParams{}, err
	}
	return sqlc.ListBillingUsageParams{
		OrganizationID: org,
		DateFrom:       pgconv.NullableTimestamptz(page.From),
		DateTo:         pgconv.NullableTimestamptz(page.To),
		PageSize:       page.Limit + 1,
		PageOffset:     page.Offset,
	}, nil
}
