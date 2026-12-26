package wallet

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/billing/accounts"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
	"github.com/kegryn/kegryn/server/pkg/listquery"
)

func RegisterRoutes(router chi.Router, reader *Reader, auth func(http.Handler) http.Handler) {
	api := httpapi.Mount(router.With(auth), "")
	accounts.Register(api, httpapi.Route{
		ID:     "getWallet",
		Method: http.MethodGet,
		Path:   "/billing/wallet",
		Output: httpapi.Success[Snapshot]{},
	}, reader.Get)
	params := httpapi.PageParams("created_at", "amount_micros", "kind")
	params = append(
		params,
		&huma.Param{
			Name: "kind",
			In:   "query",
			Schema: &huma.Schema{
				Type: "string",
				Enum: []any{"topup", "grant", "usage", "expiry", "adjustment", "refund"},
			},
		},
		&huma.Param{
			Name:   "bucket",
			In:     "query",
			Schema: &huma.Schema{Type: "string", Enum: []any{"monthly", "prepaid"}},
		},
	)
	accounts.Register(api, httpapi.Route{
		ID:         "listBillingLedger",
		Method:     http.MethodGet,
		Path:       "/billing/ledger",
		Output:     listquery.Result[LedgerEntry]{},
		Parameters: params,
	}, reader.Ledger)
}
