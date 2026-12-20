package routing

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/database/testdb"
	"github.com/kegryn/kegryn/server/internal/security/egress"
	"github.com/kegryn/kegryn/server/internal/telephony/trunks"
	"github.com/kegryn/kegryn/server/pkg/apperror"
)

func TestCarrierFailover(t *testing.T) {
	dsn := os.Getenv("BYOC_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set BYOC_TEST_DATABASE_URL for carrier routing tests")
	}
	db := testdb.FreshWithDSN(t, dsn, "../../../migrations")
	ctx := context.Background()
	org, primary, backup := uuid.New(), uuid.New(), uuid.New()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO organizations(id,name,email) VALUES ($1,'BYOC','test@example.test')", org)
	exec("INSERT INTO billing_accounts(organization_id) VALUES ($1)", org)
	queries := sqlc.New(db)
	svc := NewService(NewRepository(queries, db), nil, entitlements.NewService(db))
	req := OutboundRequest{OrganizationID: org, TrunkID: &primary, FallbackTrunkIDs: []uuid.UUID{backup}, Destination: "+15555550100"}
	repo := trunks.NewRepository(queries)
	for _, id := range []uuid.UUID{primary, backup} {
		exec("INSERT INTO trunks(id,organization_id,name) VALUES ($1,$2,$3)", id, org, id.String())
		exec("INSERT INTO trunk_endpoints(id,organization_id,trunk_id,host,port) VALUES ($1,$2,$1,'carrier.example.test',5060)", id, org)
	}
	var failure *apperror.AppError
	if _, err := svc.ResolveOutbound(ctx, req); !errors.As(err, &failure) || failure.Status != 403 {
		t.Fatalf("expected plan denial, got %v", err)
	}
	exec("INSERT INTO billing_contracts VALUES ($1,now()-interval '1 day',now()+interval '1 day',250,5,30,500,1000)", org)
	check := func(want uuid.UUID) {
		t.Helper()
		decision, err := svc.ResolveOutbound(ctx, req)
		route, ok := decision.Primary()
		if want == uuid.Nil && !ok && errors.As(err, &failure) && failure.Status == 404 {
			return
		}
		if err != nil || !ok || route.TrunkID != want {
			t.Fatalf("want %s, got %+v, %v", want, decision, err)
		}
	}
	check(primary)
	carrier, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer carrier.Close()
	probe := trunks.SIPOptionsProber{Policy: egress.Policy{AdditionalAllowedIPs: []netip.Addr{netip.MustParseAddr("127.0.0.1")}}}
	endpoint := sqlc.TrunkEndpoint{Host: "127.0.0.1", Port: int32(carrier.LocalAddr().(*net.UDPAddr).Port), Transport: "udp"}
	simulate := func(id uuid.UUID, status string, healthy bool) {
		t.Helper()
		deadline, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		go func() {
			buf := make([]byte, 2048)
			_, addr, err := carrier.ReadFrom(buf)
			if err != nil {
				return
			}
			for _, s := range []string{"100 Trying", status} {
				_, _ = carrier.WriteTo([]byte("SIP/2.0 "+s+"\r\nContent-Length: 0\r\n\r\n"), addr)
			}
		}()
		code, err := probe.Probe(deadline, endpoint)
		if (err == nil) != healthy {
			t.Fatalf("%s: %d %v", status, code, err)
		}
		now := time.Now()
		if healthy {
			err = repo.MarkHealthy(ctx, id, now, code, 1)
		} else {
			err = repo.MarkProbeFailed(ctx, id, now, 1, err.Error(), 1, now.Add(time.Minute))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	simulate(primary, "503 Service Unavailable", false)
	check(backup)
	simulate(backup, "502 Bad Gateway", false)
	check(uuid.Nil)
	simulate(primary, "407 Proxy Authentication Required", true)
	check(primary)
}
