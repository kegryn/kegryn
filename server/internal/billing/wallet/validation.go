package wallet

import (
	"net/url"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/pgconv"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/pkg/listquery"
)

func ledgerParams(values url.Values, org uuid.UUID) (sqlc.ListBillingLedgerParams, error) {
	page, err := listquery.ParsePage(
		values,
		[]string{"created_at", "amount_micros", "kind"},
		"kind",
		"bucket",
	)
	if err != nil {
		return sqlc.ListBillingLedgerParams{}, err
	}
	p := listquery.Parser{Values: values}
	kind := p.Text("kind")
	if err := listquery.Enum(
		"kind",
		kind,
		"topup",
		"grant",
		"usage",
		"expiry",
		"adjustment",
		"refund",
	); err != nil {
		return sqlc.ListBillingLedgerParams{}, err
	}
	bucket := p.Text("bucket")
	if err := listquery.Enum("bucket", bucket, "monthly", "prepaid"); err != nil {
		return sqlc.ListBillingLedgerParams{}, err
	}
	return sqlc.ListBillingLedgerParams{
		SortKey:        page.SortKey,
		Kind:           kind,
		Bucket:         bucket,
		OrganizationID: org,
		DateFrom:       pgconv.NullableTimestamptz(page.From),
		DateTo:         pgconv.NullableTimestamptz(page.To),
		PageSize:       page.Limit + 1,
		PageOffset:     page.Offset,
	}, p.Err
}
