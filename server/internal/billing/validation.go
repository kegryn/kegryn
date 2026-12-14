package billing

import (
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/kegryn/kegryn/server/internal/billing/accounts"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/pkg/apperror"
	"github.com/kegryn/kegryn/server/pkg/listquery"
)

func historyPage(r *http.Request) (sqlc.ListBillingUsageParams, error) {
	var page sqlc.ListBillingUsageParams
	org, err := accounts.OrganizationID(r)
	if err != nil {
		return page, apperror.NewBadRequest("organization required")
	}
	page.OrganizationID = org
	q := r.URL.Query()
	page.PageSize = 51
	if q.Has("limit") {
		n, err := strconv.ParseInt(q.Get("limit"), 10, 32)
		if err != nil || n < 1 || n > 100 {
			return page, apperror.NewBadRequest("limit must be between 1 and 100")
		}
		page.PageSize = int32(n) + 1
	}
	if q.Has("offset") {
		n, err := strconv.ParseInt(q.Get("offset"), 10, 32)
		if err != nil || n < 0 {
			return page, apperror.NewBadRequest("invalid offset")
		}
		page.PageOffset = int32(n)
	}
	p := listquery.Parser{Values: q}
	from, to := p.Time("from"), p.Time("to")
	if p.Err != nil {
		return page, p.Err
	}
	if from != nil && to != nil && !from.Before(*to) {
		return page, apperror.NewBadRequest("from must precede to")
	}
	if from != nil {
		page.DateFrom = pgtype.Timestamptz{Time: *from, Valid: true}
	}
	if to != nil {
		page.DateTo = pgtype.Timestamptz{Time: *to, Valid: true}
	}
	return page, nil
}
