package actions

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/sqlc/fixtures"
	"github.com/kegryn/kegryn/server/internal/runtime/testdb"

	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/platform/middleware"
	"github.com/kegryn/kegryn/server/internal/runtime/authorization"
	"github.com/kegryn/kegryn/server/internal/runtime/tools"
	"github.com/kegryn/kegryn/server/internal/security/authn"
)

type membership struct{}

func (membership) GetOrganizationMember(context.Context, sqlc.GetOrganizationMemberParams) (sqlc.OrganizationMember, error) {
	return sqlc.OrganizationMember{Role: "admin"}, nil
}

func TestApprovalDispatchAndAudit(t *testing.T) {
	ctx := t.Context()
	db := testdb.Open(t)
	fixture := fixtures.New(db)
	org, agent, session, instance, actor := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	var received atomic.Int32
	secret := strings.Repeat("a", 32)
	destination := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count := received.Add(1)
		body, _ := io.ReadAll(r.Body)
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write(body)
		if r.Method != "POST" || r.Header.Get("X-Kegryn-Signature") != hex.EncodeToString(mac.Sum(nil)) ||
			r.Header.Get("Idempotency-Key") == "" || !strings.Contains(string(body), org.String()) {
			t.Error("invalid signed delivery")
		}
		if count > 1 {
			w.WriteHeader(202)
			return
		}
		w.WriteHeader(204)
	}))
	defer destination.Close()
	name := "ext_callback"
	file := filepath.Join(t.TempDir(), "registry.json")
	data, _ := json.Marshal([]connector{{org, name, "Request callback", "eu", destination.URL, secret}})
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := New(db, file, "us"); err == nil {
		t.Fatal("wrong region accepted")
	}
	s, err := New(db, file, "eu")
	if err != nil {
		t.Fatal(err)
	}
	s.client.Transport = destination.Client().Transport
	router := chi.NewRouter()
	access := middleware.NewOrganizationMiddleware(membership{})
	s.Register(router.With(access.Require, access.RequireAccess("voice-agents")))
	api := func(tenant uuid.UUID, method, path, body string, status int) string {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("X-Organization-ID", tenant.String())
		principal := authn.Principal{Subject: authn.Subject{ID: actor, Type: authn.SubjectUser}, Credential: authn.Credential{Type: authn.CredentialBFFAssertion}}
		out := httptest.NewRecorder()
		router.ServeHTTP(out, req.WithContext(authn.WithPrincipal(ctx, principal)))
		if out.Code != status {
			t.Fatalf("%s: %d %s", path, out.Code, out.Body.String())
		}
		return out.Body.String()
	}
	testdb.SeedAgent(t, db, org, agent, instance)
	path := "/agents/" + agent.String() + "/actions/" + name
	api(org, "PUT", path, `{"mode":"approval"}`, 204)
	s.region = "us"
	api(org, "GET", "/actions/audit.ndjson", "", 403)
	s.region = "eu"
	testdb.StartSession(t, db, org, agent, instance, session)
	defs, err := s.Definitions(ctx, org, session)
	if err != nil || len(defs) != 1 || defs[0].Name != name {
		t.Fatalf("definitions: %v %v", defs, err)
	}
	baseline := api(org, "GET", "/actions/audit.ndjson", "", 200)
	if !strings.Contains(baseline, "permission") {
		t.Fatal("missing permission history")
	}
	simulation := "/sessions/" + session.String() + "/actions/" + name + "/simulate"
	if !strings.Contains(api(org, "GET", simulation, "", 200), "approval") || !strings.Contains(api(uuid.New(), "GET", simulation, "", 200), "denied") {
		t.Fatal("simulation scope")
	}
	if got := api(org, "GET", "/actions/audit.ndjson", "", 200); got != baseline {
		t.Fatal("simulation wrote audit records")
	}
	digest := sha256.Sum256([]byte("{}"))
	req := authorization.Request{OrganizationID: org, CallID: session, SessionID: session, InstanceID: instance, AgentID: agent, Generation: 1, Operation: "invoke", ToolName: name, ArgumentsDigest: digest[:]}
	review := func(task string, approve bool) tools.Execution {
		t.Helper()
		request := req
		request.TaskID = task
		type result struct {
			grant authorization.Grant
			err   error
		}
		done := make(chan result, 1)
		go func() { grant, e := s.Authorize(ctx, request); done <- result{grant, e} }()
		var id string
		for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); {
			var list struct {
				Data []struct {
					ID string `json:"invocation_id"`
				}
			}
			if e := json.Unmarshal([]byte(api(org, "GET", "/actions/approvals", "", 200)), &list); e != nil {
				t.Fatal(e)
			}
			if len(list.Data) > 0 {
				id = list.Data[0].ID
				break
			}
			select {
			case got := <-done:
				t.Fatalf("early grant: %v", got.err)
			case <-time.After(10 * time.Millisecond):
			}
		}
		if id == "" {
			t.Fatal("no pending action")
		}
		body := `{"approved":true}`
		if !approve {
			body = `{"approved":false}`
		}
		decision := "/actions/approvals/" + id
		api(uuid.New(), "POST", decision, body, 409)
		api(org, "POST", decision, body, 204)
		api(org, "POST", decision, body, 409)
		got := <-done
		if approve && got.err != nil || !approve && !errors.Is(got.err, denied) {
			t.Fatalf("approval: %v", got.err)
		}
		return tools.Execution{Token: got.grant.Token, SessionID: session, InstanceID: instance, TaskID: task, Arguments: []byte("{}")}
	}
	review("reject", false)
	execution := review("approve", true)
	output, err := s.Execute(ctx, execution)
	if err != nil || !strings.Contains(string(output), "succeeded") {
		t.Fatalf("execute %s: %v", output, err)
	}
	if _, err = s.Execute(ctx, execution); !errors.Is(err, denied) {
		t.Fatal("replay")
	}
	expired := review("expire", true)
	if err = fixture.ExpireTestGrant(ctx, fixtures.ExpireTestGrantParams{SessionID: session, TaskID: "expire"}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Execute(ctx, expired); !errors.Is(err, denied) {
		t.Fatal("expired")
	}
	if err := sqlc.New(db).RecoverActions(ctx); err != nil {
		t.Fatal(err)
	}
	revoked := review("revoke", true)
	api(org, "PUT", path, `{"mode":"disabled"}`, 204)
	if _, err = s.Execute(ctx, revoked); !errors.Is(err, denied) {
		t.Fatal("revoked")
	}
	api(org, "PUT", path, `{"mode":"automatic"}`, 204)
	if !strings.Contains(api(org, "GET", simulation, "", 200), "denied") {
		t.Fatal("new grant reached old call")
	}
	if received.Load() != 1 {
		t.Fatal("duplicate delivery")
	}
	call := "/calls/" + session.String() + "/actions/"
	if !strings.Contains(api(org, "GET", call+"receipts", "", 200), "succeeded") {
		t.Fatal("receipt missing")
	}
	timeline := api(org, "GET", call+"timeline", "", 200)
	if !strings.Contains(timeline, "expired") || !strings.Contains(timeline, "rejected") || !strings.Contains(timeline, actor.String()) {
		t.Fatal("timeline missing review")
	}
	audit := api(org, "GET", "/actions/audit.ndjson", "", 200)
	if !strings.Contains(audit, "executing") || strings.Contains(audit, secret) || strings.Contains(audit, execution.Token) || api(uuid.New(), "GET", "/actions/audit.ndjson", "", 200) != "" {
		t.Fatal("audit boundary")
	}
	// A replacement grant applies only on a fresh call. Acceptance without a
	// definitive result must remain unknown and must never cause a replay.
	fresh := uuid.New()
	testdb.StartSession(t, db, org, agent, instance, fresh)
	req.CallID, req.SessionID, req.TaskID = fresh, fresh, "auto"
	grant, err := s.Authorize(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	auto := tools.Execution{SessionID: fresh, InstanceID: instance, TaskID: req.TaskID, Token: grant.Token, Arguments: []byte("{}")}
	output, err = s.Execute(ctx, auto)
	if err != nil || !strings.Contains(string(output), "unknown") {
		t.Fatalf("ambiguous response: %s %v", output, err)
	}
	if _, err = s.Execute(ctx, auto); !errors.Is(err, denied) || received.Load() != 2 {
		t.Fatal("replayed unknown outcome")
	}
	req.TaskID = "hangup"
	grant, err = s.Authorize(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	auto.TaskID, auto.Token = req.TaskID, grant.Token
	if err = fixture.EndTestCall(ctx, fixtures.EndTestCallParams{CallID: fresh}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Execute(ctx, auto); !errors.Is(err, denied) || received.Load() != 2 {
		t.Fatal("dispatch after hangup")
	}

}
