package wallet

import (
	"net/url"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/pgconv"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/pkg/listquery"
)

func ledgerParams(values url.Values, org uuid.UUID) (sqlc.ListBillingLedgerParams, error) {
	page, err := listquery.ParsePage(values)
	if err != nil {
		return sqlc.ListBillingLedgerParams{}, err
	}
	return sqlc.ListBillingLedgerParams{
		OrganizationID: org,
		DateFrom:       pgconv.NullableTimestamptz(page.From),
		DateTo:         pgconv.NullableTimestamptz(page.To),
		PageSize:       page.Limit + 1,
		PageOffset:     page.Offset,
	}, nil
}
