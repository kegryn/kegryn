package billing_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/kegryn/kegryn/server/internal/billing"
	"github.com/kegryn/kegryn/server/internal/billing/admission"
	"github.com/kegryn/kegryn/server/internal/billing/automation"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/billing/wallet"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/integrations/coturn"
	"github.com/kegryn/kegryn/server/internal/integrations/opensips"
	"github.com/kegryn/kegryn/server/internal/platform/middleware"
	"github.com/kegryn/kegryn/server/internal/runtime/sessions"
	"github.com/kegryn/kegryn/server/internal/security/authn"
	"github.com/kegryn/kegryn/server/internal/telephony/calls"
	"github.com/kegryn/kegryn/server/internal/telephony/routing"
	"github.com/kegryn/kegryn/server/internal/telephony/webrtc"
)

type allowTURN struct{}

func (allowTURN) AllowFixedWindow(context.Context, string, int64, time.Duration) (bool, error) {
	return true, nil
}

func turnService(t *testing.T, a account) *webrtc.Service {
	t.Helper()
	client, err := coturn.New(coturn.Config{AuthSecret: uuid.NewString(), URLs: []string{"turn:relay.example.test:3478"}})
	if err != nil {
		t.Fatal(err)
	}
	svc, err := webrtc.NewService(client, allowTURN{}, sqlc.New(a.db))
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

func (a account) outbound(t *testing.T) sqlc.CommitOutboundTrafficParams {
	t.Helper()
	id := uuid.New()
	a.exec(t, `
        INSERT INTO calls(id, organization_id, direction, from_uri, to_uri, sip_call_id)
        VALUES ($1,$2,'outbound','sip:a','sip:b',gen_random_uuid()::text)
    `, id, a.org)
	return sqlc.CommitOutboundTrafficParams{ID: id, OrganizationID: a.org}
}

func TestInfrastructureBudgetRace(t *testing.T) {
	a := setup(t, hold)
	second := uuid.New()
	a.exec(t, "INSERT INTO organizations(id, name, email) VALUES ($1, 'Second', 'billing@example.com')", second)
	a.exec(t, `
        UPDATE traffic_policies SET daily_micros=40, monthly_micros=30 WHERE scope='global'
    `)
	turn := turnService(t, a)
	if _, err := turn.Issue(t.Context(), a.org); !admission.TrafficDenied(err) {
		t.Fatalf("unpriced relay: %v", err)
	}
	a.exec(t, `
        INSERT INTO traffic_policies(scope,setup_micros,second_micros,max_seconds)
        VALUES ('provider:turn',10,0,60),('provider:outbound',5,1,5)
    `)
	q := sqlc.New(a.db)
	var calls [6]sqlc.CommitOutboundTrafficParams
	for i := range calls {
		calls[i] = a.outbound(t)
	}
	results := compete(t, 12, func(ctx context.Context, i int) error {
		if i < len(calls) {
			_, err := q.CommitOutboundTraffic(ctx, calls[i])
			return err
		}
		_, err := turn.Issue(ctx, second)
		return err
	})
	accepted := 0
	for _, err := range results {
		if err == nil {
			accepted++
		} else if !admission.TrafficDenied(err) {
			t.Fatal(err)
		}
	}
	var committed int
	err := a.db.QueryRow(t.Context(), "SELECT sum(committed_micros) FROM traffic_commitments").Scan(&committed)
	if err != nil || accepted != 3 || committed != 30 {
		t.Fatalf("accepted %d committed %d: %v", accepted, committed, err)
	}
	a.check(t, hold, 0, 0, 0)
}

func TestEdgeSuspensionAndDeadline(t *testing.T) {
	a := setup(t, hold)
	ctx := t.Context()
	q := sqlc.New(a.db)
	trunk := uuid.New()
	a.exec(t, `INSERT INTO trunks(id,organization_id,name,inbound_enabled) VALUES ($1,$2,'Test',true)`, trunk, a.org)
	a.exec(t, `
        INSERT INTO phone_numbers(organization_id,trunk_id,number,country_code)
        VALUES ($1,$2,'+15551234567','US')
    `, a.org, trunk)
	a.exec(t, "INSERT INTO traffic_policies(scope,max_seconds) VALUES ($1,45)", "org:"+a.org.String())
	turn := turnService(t, a)
	before := time.Now()
	issued, err := turn.Issue(ctx, a.org)
	if err != nil || issued.ExpiresAt.After(time.Now().Add(45*time.Second)) || issued.ExpiresAt.Before(before.Add(43*time.Second)) {
		t.Fatalf("unexpected TURN expiry %v: %v", issued.ExpiresAt, err)
	}
	var id uuid.UUID
	var seconds int32
	inbound := func() error {
		return a.db.QueryRow(ctx, `SELECT admission_id,seconds FROM admit_inbound_traffic($1,'+15551234567')`,
			trunk).Scan(&id, &seconds)
	}
	if err := inbound(); err != nil || seconds != 45 {
		t.Fatalf("inbound duration %d: %v", seconds, err)
	}
	params := sqlc.InboundTrafficAllowedParams{ID: id, OrganizationID: a.org}
	a.exec(t, `INSERT INTO calls(id,organization_id,direction,from_uri,to_uri,state)
        VALUES ($1,$2,'inbound','sip:x','sip:y','ringing')`, id, a.org)
	if ok, err := q.InboundTrafficAllowed(ctx, params); err != nil || !ok {
		t.Fatalf("inbound admission: %v", err)
	}
	out := a.outbound(t)
	if duration, err := q.CommitOutboundTraffic(ctx, out); err != nil || duration != 45 {
		t.Fatalf("outbound duration %d: %v", duration, err)
	}
	// Price the next two stages together, even without a runtime worker.
	a.exec(t, "UPDATE traffic_policies SET daily_micros=20 WHERE scope=$1", "org:"+a.org.String())
	a.exec(t, `INSERT INTO traffic_policies(scope,setup_micros,second_micros)
		VALUES ('provider:inbound',10,0),('provider:turn',10,0),('provider:outbound',10,0)`)
	if err := inbound(); err != nil {
		t.Fatal(err)
	}
	if _, err := turn.Issue(ctx, a.org); err != nil {
		t.Fatal(err)
	}
	if _, err := q.CommitOutboundTraffic(ctx, a.outbound(t)); !admission.TrafficDenied(err) {
		t.Fatalf("organization pre-runtime budget: %v", err)
	}
	a.exec(t, "UPDATE traffic_policies SET daily_micros=NULL WHERE scope=$1", "org:"+a.org.String())
	a.exec(t, "UPDATE traffic_policies SET suspended=true WHERE scope='global'")
	if err := inbound(); !admission.TrafficDenied(err) {
		t.Fatalf("inbound suspension: %v", err)
	}
	if _, err := q.CommitOutboundTraffic(ctx, a.outbound(t)); !admission.TrafficDenied(err) {
		t.Fatalf("outbound suspension: %v", err)
	}
	if _, err := turn.Issue(ctx, a.org); !admission.TrafficDenied(err) {
		t.Fatalf("TURN suspension: %v", err)
	}
	if ok, err := q.InboundTrafficAllowed(ctx, params); err != nil || ok {
		t.Fatalf("inbound still allowed: %v", err)
	}
	blocked, err := q.BlockedOutboundCalls(ctx)
	if err != nil || len(blocked) != 1 || blocked[0].ID != out.ID {
		t.Fatalf("blocked calls %d: %v", len(blocked), err)
	}
	a.exec(t, "UPDATE traffic_policies SET suspended=false WHERE scope='global'")
	a.exec(t, "UPDATE calls SET created_at=now()-interval '46 seconds' WHERE id=$1", out.ID)
	blocked, err = q.BlockedOutboundCalls(ctx)
	if err != nil || len(blocked) != 1 || blocked[0].ID != out.ID {
		t.Fatalf("deadline scan: %v %v", blocked, err)
	}
}

func TestProviderBudgetRollbackAndLiveStop(t *testing.T) {
	a := setup(t, 5*hold)
	ctx := t.Context()
	call := a.pending(t)
	a.exec(t, `UPDATE runtime_sessions SET model_configuration='{"stt":{"provider":"voice"},"tts":{"provider":"voice"}}'`)
	a.exec(t, `
        INSERT INTO traffic_policies(scope,daily_micros,setup_micros,second_micros)
        VALUES ('provider:model:voice',19,10,0),('provider:runtime',100,5,0)
    `)
	q := sqlc.New(a.db)
	repo := sessions.NewRepository(a.db, q)
	policy := entitlements.NewService(a.db)
	if err := repo.Admit(ctx, call, policy); !errors.Is(err, wallet.ErrFunds) {
		t.Fatalf("provider cap: %v", err)
	}
	var count int
	if err := a.db.QueryRow(ctx, "SELECT count(*) FROM traffic_totals").Scan(&count); err != nil || count != 0 {
		t.Fatalf("partial budget debits %d: %v", count, err)
	}
	a.check(t, 5*hold, 0, 0, 0)
	a.exec(t, "UPDATE traffic_policies SET daily_micros=20 WHERE scope='provider:model:voice'")
	if err := repo.Admit(ctx, call, policy); err != nil {
		t.Fatal(err)
	}
	if err := repo.Transition(ctx, call, "starting", "active"); err != nil {
		t.Fatal(err)
	}
	a.exec(t, "UPDATE traffic_policies SET suspended=true WHERE scope='provider:model:voice'")
	id := uuid.MustParse(call.ID)
	err := sessions.Renew(ctx, a.db, sqlc.RenewRuntimeSessionParams{SessionID: id, Generation: 1, InstanceID: a.worker})
	if !errors.Is(err, wallet.ErrFunds) || a.session(t, id).State != "failed" {
		t.Fatalf("provider suspension: %v", err)
	}
}

func TestDailySpendAndRollover(t *testing.T) {
	a := setup(t, 5*hold)
	ctx := t.Context()
	repo := sessions.NewRepository(a.db, sqlc.New(a.db))
	policy := entitlements.NewService(a.db)
	a.exec(t, `UPDATE billing_wallets SET daily_limit_micros=$1,daily_spent_micros=1,
        usage_limit_micros=$2`, hold, 3*hold)
	call := a.pending(t)
	if err := repo.Admit(ctx, call, policy); !errors.Is(err, wallet.ErrFunds) {
		t.Fatalf("daily spend: %v", err)
	}
	a.exec(t, "UPDATE billing_wallets SET usage_day=usage_day-1")
	if err := repo.Admit(ctx, call, policy); err != nil {
		t.Fatal(err)
	}
	if err := repo.Admit(ctx, a.pending(t), policy); !errors.Is(err, wallet.ErrFunds) {
		t.Fatalf("held credits: %v", err)
	}
	a.check(t, 4*hold, 0, hold, 0)
}

func TestOutboundDispatchAndEmergencyStop(t *testing.T) {
	a := setup(t, hold)
	ctx, cancel := context.WithCancel(t.Context())
	trunk := uuid.New()
	a.exec(t, "INSERT INTO trunks(id,organization_id,name) VALUES ($1,$2,'Outbound')", trunk, a.org)
	a.exec(t, "INSERT INTO trunk_endpoints(organization_id,trunk_id,host) VALUES ($1,$2,'8.8.8.8')", a.org, trunk)
	type request struct {
		ID     int
		Method string
		Params map[string]any
	}
	commands := make(chan request, 8)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var cmd request
		if err := json.NewDecoder(r.Body).Decode(&cmd); err != nil {
			t.Error(err)
			return
		}
		commands <- cmd
		reply := opensips.Response{JSONRPC: "2.0", ID: cmd.ID, Result: "OK"}
		if cmd.Method == opensips.CommandOriginate {
			reply.Result = map[string]string{"Status": "200 OK"}
		}
		if err := json.NewEncoder(w).Encode(reply); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	defer cancel()
	client, err := opensips.New(ctx, opensips.DefaultConfig(server.URL))
	if err != nil {
		t.Fatal(err)
	}
	q := sqlc.New(a.db)
	policy := entitlements.NewService(a.db)
	router := routing.NewService(routing.NewRepository(q, a.db), nil, policy)
	svc := calls.NewService(calls.NewRepository(q, a.db), router, client, policy)
	req := calls.CreateRequest{TrunkID: &trunk, FromURI: "+15551234567", ToURI: "+15551234568"}
	call, err := svc.Create(ctx, a.org, req)
	if err != nil {
		t.Fatal(err)
	}
	if len(commands) != 1 || (<-commands).Method != opensips.CommandOriginate {
		t.Fatal("expected one INVITE")
	}
	a.exec(t, "UPDATE traffic_policies SET suspended=true WHERE scope='global'")
	if _, err := svc.Create(ctx, a.org, req); err == nil || len(commands) != 0 {
		t.Fatalf("suspended dispatch: %v", err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		svc.EnforceTraffic(ctx, func(err error) { t.Error(err) })
	}()
	defer func() { cancel(); <-done }()
	select {
	case cmd := <-commands:
		if cmd.Method != opensips.CommandTerminateDialog || cmd.Params["dialog_id"] != *call.SipCallID {
			t.Fatalf("wrong hangup: %v", cmd)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no emergency hangup")
	}
}

func TestOpenEndedTrafficRenewal(t *testing.T) {
	a := setup(t, hold)
	ctx := t.Context()
	q := sqlc.New(a.db)
	out := a.outbound(t)
	a.exec(t, "UPDATE calls SET created_at = now() - interval '2 hours' WHERE id=$1", out.ID)
	a.exec(t, `INSERT INTO traffic_policies(scope, setup_micros, second_micros, daily_micros)
		VALUES ('provider:outbound', 5, 1, 125)`)
	if seconds, err := q.CommitOutboundTraffic(ctx, out); err != nil || seconds != 0 {
		t.Fatalf("open-ended admission: %d %v", seconds, err)
	}
	live := func(want bool) {
		t.Helper()
		ok, err := q.TrafficLive(ctx, sqlc.TrafficLiveParams{OrganizationID: a.org, CallID: out.ID})
		if err != nil || ok != want {
			t.Fatalf("live=%v want=%v: %v", ok, want, err)
		}
	}
	live(true)
	for range 2 {
		a.exec(t, "UPDATE traffic_commitments SET funded_until=now()+interval '10 seconds'")
		for _, err := range compete(t, 6, func(ctx context.Context, _ int) error { return q.RenewTraffic(ctx) }) {
			if err != nil {
				t.Fatal(err)
			}
		}
		var committed int
		if err := a.db.QueryRow(ctx, "SELECT committed_micros FROM traffic_commitments").Scan(&committed); err != nil || committed != 125 {
			t.Fatalf("renewal total %d: %v", committed, err)
		}
		live(true)
	}
	a.exec(t, "UPDATE traffic_commitments SET funded_until=now()-interval '1 second'")
	live(false)
}

func TestCustomerFundedModel(t *testing.T) {
	a := setup(t, 5*hold)
	ctx := t.Context()
	call := a.pending(t)
	key := uuid.New()
	a.exec(t, `INSERT INTO provider_credentials(id,organization_id,provider,name,ciphertext)
		VALUES ($1,$2,'voice','customer','fixture')`, key, a.org)
	a.exec(t, `UPDATE runtime_sessions SET model_configuration=jsonb_build_object(
		'stt',jsonb_build_object('provider','voice','credential_id',$1::uuid))`, key)
	a.exec(t, "UPDATE traffic_policies SET daily_micros=5 WHERE scope='global'")
	a.exec(t, `INSERT INTO traffic_policies(scope,setup_micros,second_micros)
		VALUES ('provider:runtime',5,0)`)
	repo := sessions.NewRepository(a.db, sqlc.New(a.db))
	if err := repo.Admit(ctx, call, entitlements.NewService(a.db)); err != nil {
		t.Fatal(err)
	}
	var provider string
	if err := a.db.QueryRow(ctx, "SELECT string_agg(provider,',') FROM traffic_commitments").Scan(&provider); err != nil || provider != "provider:runtime" {
		t.Fatalf("unexpected charges %q: %v", provider, err)
	}
	a.check(t, 4*hold, 0, hold, 0)
}

func TestOptionalCallDuration(t *testing.T) {
	a := setup(t, hold)
	svc := automation.NewService(a.db, nil, &plans.Catalog{}, nil)
	update := func(body string, status int, seconds int32) {
		t.Helper()
		w := httptest.NewRecorder()
		svc.PatchLimits(w, httptest.NewRequest(http.MethodPatch, "/", strings.NewReader(body)), a.org)
		if w.Code != status {
			t.Fatalf("status %d for %s", w.Code, body)
		}
		out := a.outbound(t)
		got, err := sqlc.New(a.db).CommitOutboundTraffic(t.Context(), out)
		if err != nil || got != seconds {
			t.Fatalf("duration %d want %d: %v", got, seconds, err)
		}
	}
	update(`{"daily_limit_micros":0}`, 204, 0)
	update(`{"max_call_seconds":7200}`, 204, 7200)
	update(`{"daily_limit_micros":0}`, 204, 7200)
	update(`{"max_call_seconds":-1}`, 400, 7200)
	update(`{"max_call_seconds":0}`, 204, 0)
}

func TestIndependentBillingSettings(t *testing.T) {
	a := setup(t, hold)
	user := uuid.New()
	a.exec(t, "INSERT INTO users(id,email) VALUES ($1,'owner@example.org')", user)
	a.exec(t, "INSERT INTO organization_members(organization_id,user_id,role) VALUES ($1,$2,'owner')", a.org, user)
	principal := authn.Principal{
		Subject:    authn.Subject{Type: authn.SubjectUser, ID: user},
		Credential: authn.Credential{Type: authn.CredentialSession, ID: uuid.New()},
	}
	orgs := middleware.NewOrganizationMiddleware(sqlc.New(a.db))
	router := chi.NewRouter()
	router.Route("/v1", func(api chi.Router) {
		api.Use(orgs.Require)
		billing.RegisterRoutes(router, api, billing.New(a.db, nil, &plans.Catalog{}), orgs.RequireAccess)
	})
	send := func(method, url, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, url, strings.NewReader(body))
		req.Header.Set("X-Organization-ID", a.org.String())
		router.ServeHTTP(w, req.WithContext(authn.WithPrincipal(req.Context(), principal)))
		return w
	}
	old := "/v1/organizations/" + a.org.String() + "/billing"
	for method, path := range map[string]string{"GET": "/limits", "PATCH": "/limits", "PUT": "/wallet", "POST": "/subscription"} {
		if w := send(method, old+path, ""); w.Code != 404 {
			t.Fatalf("removed route %s %s returned %d", method, path, w.Code)
		}
	}
	request := func(method, path, body string, status int) []byte {
		t.Helper()
		w := send(method, "/v1/billing/"+path, body)
		if w.Code != status || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s %s returned %d %s", method, path, w.Code, w.Body)
		}
		return w.Body.Bytes()
	}
	check := func(path, want string) {
		t.Helper()
		var result struct{ Data map[string]any }
		var expected map[string]any
		if json.Unmarshal(request("GET", path, "", 200), &result) != nil || json.Unmarshal([]byte(want), &expected) != nil || !reflect.DeepEqual(result.Data, expected) {
			t.Fatalf("%s returned %v, want %s", path, result.Data, want)
		}
	}
	const limits = `{"daily_limit_micros":123,"monthly_limit_micros":456,"max_call_seconds":1800}`
	const recharge = `{"auto_recharge":false,"threshold_micros":10000,"recharge_micros":20000000,"recharge_limit_micros":60000000}`
	check("limits", `{"daily_limit_micros":0,"monthly_limit_micros":0,"max_call_seconds":0}`)
	request("PATCH", "limits", limits, 204)
	request("PUT", "auto-recharge", recharge, 204)
	check("limits", limits)
	request("PATCH", "limits", `{"daily_limit_micros":0}`, 204)
	for _, bad := range []string{recharge, `{}`, `null`, `{"monthly_limit_micros":-1}`, `{"max_call_seconds":86401}`, `{"usage_limit_micros":1}`} {
		request("PATCH", "limits", bad, 400)
	}
	request("PUT", "auto-recharge", limits, 400)
	check("auto-recharge", recharge)
	check("limits", `{"daily_limit_micros":0,"monthly_limit_micros":456,"max_call_seconds":1800}`)
	a.exec(t, "UPDATE organization_members SET role='member' WHERE user_id=$1", user)
	check("auto-recharge", recharge)
	for _, path := range []string{"subscription/pause", "subscription/resume", "subscription/change", "subscription/cancel"} {
		if w := send("POST", "/v1/billing/"+path, ""); w.Code != 403 {
			t.Fatalf("%s returned %d for member", path, w.Code)
		}
	}
	if w := send("PATCH", "/v1/billing/limits", limits); w.Code != 403 {
		t.Fatalf("member update returned %d", w.Code)
	}
}
