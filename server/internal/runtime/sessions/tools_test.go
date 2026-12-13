package sessions

import (
	"crypto/sha256"
	"errors"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/platform/middleware"
	"github.com/kegryn/kegryn/server/internal/runtime/authorization"
	"github.com/kegryn/kegryn/server/internal/runtime/tools"
	"github.com/kegryn/kegryn/server/internal/security/authn"
)

func TestAgentToolPermissions(t *testing.T) {
	db := testDatabase(t)
	row := pending(t, db, 0)
	org := row.OrganizationID
	path := "/agents/" + row.AgentID.String() + "/tools"
	router := chi.NewRouter()
	m := middleware.NewOrganizationMiddleware()
	router.Use(m.Require, m.RequireAccess("voice-agents"))
	tools.RegisterRoutes(router, tools.NewService(tools.NewRepository(db, sqlc.New(db))))
	request := func(tenant uuid.UUID, scope, method, suffix, body string, want int) string {
		t.Helper()
		principal := authn.Principal{
			OrganizationID: tenant,
			Credential:     authn.Credential{Type: authn.CredentialOrganizationToken},
			Subject:        authn.Subject{ID: uuid.New(), Type: authn.SubjectOrganizationToken},
			Scopes:         []string{"voice-agents:" + scope},
		}
		req := httptest.NewRequestWithContext(
			authn.WithPrincipal(t.Context(), principal),
			method,
			path+suffix,
			strings.NewReader(body),
		)
		result := httptest.NewRecorder()
		router.ServeHTTP(result, req)
		if result.Code != want {
			t.Fatalf("%s %s: got %d, want %d: %s", method, suffix, result.Code, want, result.Body)
		}
		return result.Body.String()
	}
	const enable = `{"enabled":true}`
	if !strings.Contains(request(org, "read", "GET", "", "", 200), `"enabled":false`) {
		t.Fatal("tool enabled by default")
	}
	request(uuid.New(), "write", "PUT", "/call_status", enable, 404)
	request(org, "read", "PUT", "/call_status", enable, 403)
	request(org, "write", "PUT", "/other", enable, 400)
	for _, body := range []string{`{}`, `{"enabled":null}`, `{"enabled":true,"operation":"write"}`, enable + enable} {
		request(org, "write", "PUT", "/call_status", body, 400)
	}
	for range 2 {
		request(org, "write", "PUT", "/call_status", enable, 204)
	}
	if !strings.Contains(request(org, "read", "GET", "", "", 200), `"enabled":true`) {
		t.Fatal("tool not enabled")
	}
	request(org, "write", "PUT", "/call_status", `{"enabled":false}`, 204)
	if !strings.Contains(request(org, "read", "GET", "", "", 200), `"enabled":false`) {
		t.Fatal("tool not disabled")
	}
}

func TestLiveToolGrants(t *testing.T) {
	db := testDatabase(t)
	ctx := t.Context()
	q := sqlc.New(db)
	row := pending(t, db, 0)
	org, agent, owner := row.OrganizationID, row.AgentID, uuid.New()
	permissions := tools.NewService(tools.NewRepository(db, q))
	set := func(enabled bool) {
		t.Helper()
		check(
			t,
			permissions.Set(ctx, org, agent, tools.CallStatus, tools.SetPermissionRequest{Enabled: &enabled}),
		)
	}
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := db.Exec(ctx, query, args...)
		check(t, err)
	}
	set(true)
	exec("INSERT INTO runtime_instances(id,identity,endpoint) VALUES($1,'boot','localhost')", owner)
	exec(`UPDATE runtime_sessions SET runtime_instance_id=$1,state='active',
        call_status_tool_id=(SELECT call_status_tool_id FROM configured_agents WHERE id=$2)
        WHERE id=$3`, owner, agent, row.ID)
	keys, err := authorization.NewKeys()
	check(t, err)
	service := authorization.NewService(q, keys)
	gateway := tools.NewGateway(q, keys)
	digest := sha256.Sum256([]byte("{}"))
	base := authorization.Request{
		OrganizationID:  org,
		InstanceID:      owner,
		SessionID:       row.ID,
		CallID:          row.CallID,
		AgentID:         agent,
		Generation:      1,
		ToolName:        "call_status",
		Operation:       "read",
		ArgumentsDigest: digest[:],
	}
	grant := func(task string) string {
		t.Helper()
		req := base
		req.TaskID = task
		g, err := service.Authorize(ctx, req)
		check(t, err)
		return g.Token
	}
	deny := func(req authorization.Request) {
		t.Helper()
		if _, err := service.Authorize(ctx, req); !errors.Is(err, authorization.ErrDenied) {
			t.Fatalf("expected authorization denial, got %v", err)
		}
	}
	reject := func(instance, session uuid.UUID, task, token, args string) {
		t.Helper()
		_, err := gateway.Execute(ctx, tools.Execution{
			InstanceID: instance,
			SessionID:  session,
			TaskID:     task,
			Token:      token,
			Arguments:  []byte(args),
		})
		if !errors.Is(err, authorization.ErrDenied) {
			t.Fatalf("expected execution denial, got %v", err)
		}
	}
	for _, change := range []func(*authorization.Request){
		func(r *authorization.Request) { r.OrganizationID = uuid.New() },
		func(r *authorization.Request) { r.CallID = uuid.New() },
		func(r *authorization.Request) { r.AgentID = uuid.New() },
		func(r *authorization.Request) { r.InstanceID = uuid.New() },
		func(r *authorization.Request) { r.SessionID = uuid.New() },
		func(r *authorization.Request) { r.Generation++ },
	} {
		req := base
		req.TaskID = uuid.NewString()
		change(&req)
		deny(req)
	}
	token := grant("once")
	duplicate := base
	duplicate.TaskID = "once"
	deny(duplicate)
	reject(uuid.New(), row.ID, "once", token, "{}")
	reject(owner, uuid.New(), "once", token, "{}")
	reject(owner, row.ID, "other", token, "{}")
	reject(owner, row.ID, "once", token, `{"call_id":"other"}`)
	reject(owner, row.ID, "once", token, "{ }")
	claims, err := keys.Verify(ctx, token)
	check(t, err)
	claims.ExpiresAt = time.Now().Add(-time.Minute)
	expired, err := keys.Sign(ctx, claims)
	check(t, err)
	reject(owner, row.ID, "once", expired, "{}")
	var wins atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range 16 {
		wg.Go(func() {
			<-start
			data, err := gateway.Execute(
				ctx,
				tools.Execution{
					InstanceID: owner,
					SessionID:  row.ID,
					TaskID:     "once",
					Token:      token,
					Arguments:  []byte("{}"),
				},
			)
			if err == nil {
				wins.Add(1)
				if string(data) != `{"state":"active"}` {
					t.Errorf("unexpected result %s", data)
				}
			} else if !errors.Is(err, authorization.ErrDenied) {
				t.Error(err)
			}
		})
	}
	close(start)
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatalf("single-use token succeeded %d times", wins.Load())
	}
	var recorded bool
	check(
		t,
		db.QueryRow(ctx, `SELECT state='succeeded' AND consumed_at IS NOT NULL AND completed_at IS NOT NULL
        FROM tool_invocations WHERE id=$1`, claims.InvocationID).Scan(&recorded),
	)
	if !recorded {
		t.Fatal("missing execution audit")
	}

	// Each change happens after issuance and before execution. Restore the
	// fixture between cases so every denial exercises a single condition.
	for _, test := range []struct{ name, change, restore string }{
		{"hangup", "UPDATE calls SET state='completed',ended_at=now()", "UPDATE calls SET state='active',ended_at=NULL"},
		{"generation", "UPDATE runtime_sessions SET generation=2", "UPDATE runtime_sessions SET generation=1"},
		{"stopping", "UPDATE runtime_sessions SET state='stopping'", "UPDATE runtime_sessions SET state='active'"},
		{"worker", "UPDATE runtime_instances SET status='disabled'", "UPDATE runtime_instances SET status='registered'"},
		{"agent", "UPDATE agents SET status='disabled'", "UPDATE agents SET status='active'"},
		{"lease", `ALTER TABLE runtime_sessions DISABLE TRIGGER set_runtime_sessions_updated_at;
            UPDATE runtime_sessions SET updated_at=now()-interval '31 seconds';
            ALTER TABLE runtime_sessions ENABLE TRIGGER set_runtime_sessions_updated_at`,
			"UPDATE runtime_sessions SET updated_at=now()"},
		{"heartbeat", `ALTER TABLE calls DISABLE TRIGGER set_calls_updated_at;
            UPDATE calls SET updated_at=now()-interval '21 seconds';
            ALTER TABLE calls ENABLE TRIGGER set_calls_updated_at`,
			"UPDATE calls SET updated_at=now()"},
	} {
		token := grant(test.name)
		exec(test.change)
		reject(owner, row.ID, test.name, token, "{}")
		req := base
		req.TaskID = "after-" + test.name
		deny(req)
		exec(test.restore)
	}

	revoked := grant("revoked")
	set(false)
	reject(owner, row.ID, "revoked", revoked, "{}")
	set(true)
	reject(owner, row.ID, "revoked", revoked, "{}")
	base.TaskID = "after-regrant"
	deny(base)
}
