package billing_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/billing/usage"
	"github.com/kegryn/kegryn/server/internal/billing/wallet"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

func TestBillingHistoryPages(t *testing.T) {
	a := setup(t, hold)
	a.exec(t, `INSERT INTO billing_usage_records
		(organization_id,meter,source_key,quantity,unit_price_micros,amount_micros,occurred_at)
		SELECT $1,'runtime_second',n::text,n,1,n,make_date(2020,1,n)::timestamp AT TIME ZONE 'UTC'
		FROM generate_series(1,3) n`, a.org)
	a.exec(t, `INSERT INTO billing_ledger_entries
		(organization_id,bucket,kind,idempotency_key,amount_micros,created_at)
		SELECT $1,'prepaid','topup',n::text,n,make_date(2020,1,n)::timestamp AT TIME ZONE 'UTC'
		FROM generate_series(1,3) n`, a.org)

	for key, serve := range map[string]func(http.ResponseWriter, *http.Request, uuid.UUID){
		"usage":  usage.NewHandler(sqlc.New(a.db)).List,
		"ledger": wallet.NewReader(a.db, nil).Ledger,
	} {
		t.Run(key, func(t *testing.T) {
			get := func(query string, status int) []byte {
				t.Helper()
				w := httptest.NewRecorder()
				serve(w, httptest.NewRequest(http.MethodGet, "/v1/billing/"+key+"?"+query, nil), a.org)
				if w.Code != status {
					t.Fatalf("%s: got %d, want %d", query, w.Code, status)
				}
				return w.Body.Bytes()
			}
			for _, bad := range []string{"limit=0", "limit=101", "offset=-1", "from=bad", "from=2020-01-01T00:00:00Z&to=2020-01-01T00:00:00Z"} {
				get(bad, 400)
			}
			const bounds = "from=2020-01-01T00:00:00Z&to=2020-01-03T00:00:00Z"
			for _, tc := range []struct {
				query               string
				limit, offset, size int
				more                bool
				first               int
			}{
				{bounds, 50, 0, 2, false, 2},
				{bounds + "&limit=1", 1, 0, 1, true, 2},
				{bounds + "&limit=1&offset=1", 1, 1, 1, false, 1},
			} {
				var result struct{ Data map[string]json.RawMessage }
				if err := json.Unmarshal(get(tc.query, 200), &result); err != nil {
					t.Fatal(err)
				}
				var rows []struct {
					Amount int `json:"amount_micros"`
				}
				var limit, offset int
				var more bool
				for field, dst := range map[string]any{key: &rows, "limit": &limit, "offset": &offset, "has_more": &more} {
					if err := json.Unmarshal(result.Data[field], dst); err != nil {
						t.Fatal(field, err)
					}
				}
				if len(rows) != tc.size || rows[0].Amount != tc.first || limit != tc.limit || offset != tc.offset || more != tc.more {
					t.Fatalf("%s: unexpected page %s", tc.query, result.Data)
				}
			}
		})
	}
}
