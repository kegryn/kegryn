package usage

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/billing/accounts"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
	"github.com/kegryn/kegryn/server/pkg/listquery"
)

func RegisterRoutes(router chi.Router, h *Handler, auth func(http.Handler) http.Handler) {
	api := httpapi.Mount(router.With(auth), "")
	params := httpapi.PageParams("occurred_at", "amount_micros", "quantity")
	params = append(
		params,
		&huma.Param{
			Name:   "meter",
			In:     "query",
			Schema: &huma.Schema{Type: "string", Enum: []any{"runtime_second", "authorization_token"}},
		},
	)
	accounts.Register(api, httpapi.Route{
		ID:         "listBillingUsage",
		Method:     http.MethodGet,
		Path:       "/billing/usage",
		Output:     listquery.Result[UsageEntry]{},
		Parameters: params,
	}, h.List)
}
