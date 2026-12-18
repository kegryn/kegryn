package identity

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/database/testdb"
	"github.com/kegryn/kegryn/server/internal/identity/authentication"
	"github.com/kegryn/kegryn/server/internal/identity/challenges"
	"github.com/kegryn/kegryn/server/internal/identity/recovery"
	"github.com/kegryn/kegryn/server/internal/identity/sessions"
	"github.com/kegryn/kegryn/server/internal/integrations/reloop"
	"github.com/kegryn/kegryn/server/internal/integrations/valkey"
	"github.com/kegryn/kegryn/server/internal/notifications/alerts"
	mailqueue "github.com/kegryn/kegryn/server/internal/platform/email"
	"github.com/kegryn/kegryn/server/internal/platform/middleware"
	"github.com/kegryn/kegryn/server/internal/security/authn"
	"github.com/kegryn/kegryn/server/internal/security/encryption"
	"github.com/ulule/limiter/v3"
	"github.com/ulule/limiter/v3/drivers/store/memory"
)

func fresh(t *testing.T) *pgxpool.Pool { return testdb.Fresh(t, "../../migrations") }

type inbox struct {
	subject            string
	code               string
	fail               bool
	beforeConfirmation func()
}

func (i *inbox) client(t *testing.T) *reloop.Client {
	t.Helper()
	previous := http.DefaultTransport
	http.DefaultTransport = i
	t.Cleanup(func() { http.DefaultTransport = previous })
	client, err := reloop.NewClient("test", "sender@example.com")
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func (i *inbox) RoundTrip(req *http.Request) (*http.Response, error) {
	defer req.Body.Close()
	var body struct{ Subject, HTML, Text string }
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		return nil, err
	}
	match := regexp.MustCompile(`>([0-9]{6})<`).FindStringSubmatch(body.HTML)
	if len(match) != 2 || !strings.Contains(body.Text, match[1]) {
		return nil, authentication.ErrDenied
	}
	i.subject = body.Subject
	i.code = match[1]
	if i.beforeConfirmation != nil {
		i.beforeConfirmation()
	}
	if i.fail {
		return nil, authentication.ErrDelivery
	}
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"success":true,"messageId":"test"}`))}, nil
}

func TestLifecycle(t *testing.T) {
	db := fresh(t)
	ctx := t.Context()
	const origin = "https://console.test"
	email := uuid.NewString() + "@Example.com"
	const password = "a long test password"
	keys, e := challenges.NewKeys(sessions.Token())
	if e != nil {
		t.Fatal(e)
	}
	var store limiter.Store = memory.NewStore()
	if addr := os.Getenv("IDENTITY_TEST_VALKEY_ADDRESS"); addr != "" {
		client, err := valkey.NewClient(valkey.Config{Address: addr})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(client.Close)
		store, err = client.NewRateLimitStore()
		if err != nil {
			t.Fatal(err)
		}
	}
	mail := new(inbox)
	m := newModule(db, origin, keys, mail.client(t), store)
	cipher, err := encryption.New(strings.Repeat("A", 43))
	if err != nil {
		t.Fatal(err)
	}
	notices := alerts.New(mailqueue.NewService(cipher), origin)
	m.Auth.Service.Alerts = notices
	m.Credentials.Service.Alerts = notices
	r := chi.NewRouter()
	r.Use(middleware.Browser(origin))
	r.Route("/v1", func(r chi.Router) {
		RegisterRoutes(
			r,
			m,
			middleware.NewAuthnMiddleware(authn.NewResolver(m.Sessions.Service, nil)).RequireUser,
		)
	})
	call := func(method, path string, body any, cookie *http.Cookie) *httptest.ResponseRecorder {
		var b []byte
		if body != nil {
			b, _ = json.Marshal(body)
		}
		req := httptest.NewRequest(method, "/v1/"+path, bytes.NewReader(b))
		if method != "GET" {
			req.Header.Set("Origin", origin)
		}
		req.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	paths := map[string]string{
		"start":        "auth/flows",
		"identify":     "auth/flows/identify",
		"method":       "auth/flows/method",
		"cancel":       "auth/flows/current",
		"authenticate": "auth/flows/password",
		"register":     "auth/flows/register",
		"otp":          "auth/challenges",
		"verify":       "auth/challenges/verify",
		"resend":       "auth/challenges/resend",
		"recover":      "auth/recovery",
		"reset":        "auth/recovery/reset",
	}
	request := func(c authentication.Command, cookie *http.Cookie) *httptest.ResponseRecorder {
		if c.Action == "cancel" {
			return call("DELETE", paths[c.Action], c, cookie)
		}
		return call("POST", paths[c.Action], c, cookie)
	}
	var flow, sessionCookie *http.Cookie
	var v int64
	accept := func(w *httptest.ResponseRecorder, want string) authentication.Result {
		t.Helper()
		var out authentication.Result
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || out.State != want {
			t.Fatalf("want %s, got HTTP %d state %s", want, w.Code, out.State)
		}
		v = out.Version
		for _, cookie := range w.Result().Cookies() {
			if !cookie.Secure || !cookie.HttpOnly || cookie.Path != "/" {
				t.Fatal("unsafe cookie")
			}
			if cookie.MaxAge < 0 {
				continue
			}
			if cookie.Name == sessions.Cookie {
				sessionCookie = cookie
			} else {
				flow = cookie
			}
		}
		return out
	}
	type cmd = authentication.Command
	step := func(c cmd, want string) authentication.Result {
		t.Helper()
		c.Version = v
		return accept(request(c, flow), want)
	}
	deny := func(c cmd, want int) {
		t.Helper()
		c.Version = v
		if w := request(c, flow); w.Code != want {
			t.Fatalf("%s returned %d, want %d", c.Action, w.Code, want)
		}
	}
	start := func() { t.Helper(); step(cmd{Action: "start", Email: email}, "method") }
	race := func(c cmd, want string) authentication.Result {
		t.Helper()
		c.Version = v
		ch := make(chan *httptest.ResponseRecorder, 2)
		for range 2 {
			go func() { ch <- request(c, flow) }()
		}
		a, b := <-ch, <-ch
		if b.Code == 200 {
			a, b = b, a
		}
		wantFailure := http.StatusConflict
		if b.Code != wantFailure {
			t.Fatalf("duplicate %s returned %d", c.Action, b.Code)
		}
		return accept(a, want)
	}
	for _, removed := range []string{"auth/exchange", "auth/flows/cancel", "auth/password", "auth/register"} {
		response := call("POST", removed, cmd{}, nil)
		if response.Code != http.StatusNotFound {
			t.Fatalf("superseded endpoint %s returned %d", removed, response.Code)
		}
	}
	const currentPath = "auth/flows/current"
	assertNoFlow := func() {
		t.Helper()
		if response := call("GET", currentPath, nil, flow); response.Code != http.StatusNoContent {
			t.Fatalf("expected no active flow, got %d", response.Code)
		}
	}
	assertNoFlow()
	if got := call("POST", "auth/flows", map[string]string{"unexpected": "field"}, nil).Code; got != 400 {
		t.Fatalf("malformed request returned %d", got)
	}
	created := step(cmd{Action: "start"}, "identify")
	if got := call("POST", "auth/flows/identify", map[string]string{"email": email}, flow).Code; got != 400 {
		t.Fatalf("missing version returned %d", got)
	}
	deny(cmd{Action: "identify", Email: "invalid"}, 422)
	step(cmd{Action: "identify", Email: email}, "method")
	deny(cmd{Action: "register"}, 409)
	deny(cmd{Action: "method", Method: "unsupported"}, 422)
	step(cmd{Action: "method", Method: "password"}, "password")
	step(cmd{Action: "method", Method: "email_otp"}, "email_verification")
	if mail.subject != "Verify your email address" {
		t.Fatalf("unexpected email subject %q", mail.subject)
	}
	before := v
	resumed := accept(call("GET", currentPath, nil, flow), "email_verification")
	if resumed.Version != before || !resumed.ExpiresAt.Equal(created.ExpiresAt) ||
		resumed.Method == nil || *resumed.Method != "email_otp" || resumed.Email == nil || *resumed.Email != strings.ToLower(email) {
		t.Fatal("resuming changed the flow")
	}
	if request(cmd{Action: "cancel", Version: v - 1}, flow).Code != 409 {
		t.Fatal("stale cancellation accepted")
	}
	deny(cmd{Action: "verify", Code: "invalid"}, 401)
	var attempts int
	if e = db.QueryRow(ctx, "SELECT attempts FROM auth_challenges").
		Scan(&attempts); e != nil ||
		attempts != 1 {
		t.Fatal("failed attempt not recorded", e)
	}
	race(cmd{Action: "verify", Code: mail.code}, "registration")
	step(cmd{Action: "register", Name: "Test"}, "completed")
	assertNoFlow()
	if sessionCookie == nil || call("GET", "users/me", nil, sessionCookie).Code != 200 {
		t.Fatal("no authenticated profile")
	}
	for _, originHeader := range []string{"", "https://foreign.example"} {
		req := httptest.NewRequest("DELETE", "/v1/auth/sessions", nil)
		req.AddCookie(sessionCookie)
		req.Header.Set("Origin", originHeader)
		response := httptest.NewRecorder()
		r.ServeHTTP(response, req)
		if response.Code != 403 {
			t.Fatal("unexpected origin accepted")
		}
	}
	const passwordPath = "users/credentials/password"
	if got := call("POST", passwordPath, map[string]string{"password": "short"}, sessionCookie).Code; got != 422 {
		t.Fatalf("invalid password returned %d", got)
	}
	methods := call("GET", "users/credentials", nil, sessionCookie)
	if methods.Code != 200 || !strings.Contains(methods.Body.String(), `"password":false`) {
		t.Fatal("passwordless credential status")
	}
	create := call(
		"POST",
		passwordPath,
		map[string]string{"password": "initial test password"},
		sessionCookie,
	)
	if create.Code != 204 || call("GET", "users/me", nil, sessionCookie).Code != 401 {
		t.Fatal("password creation or session rotation failed", create.Code)
	}
	sessionCookie = create.Result().Cookies()[0]
	change := call(
		"PUT",
		passwordPath,
		map[string]string{
			"current_password": "initial test password",
			"password":         "second test password",
		},
		sessionCookie,
	)
	if change.Code != 204 || call("GET", "users/me", nil, sessionCookie).Code != 401 {
		t.Fatal("password update or session rotation failed", change.Code)
	}
	sessionCookie = change.Result().Cookies()[0]
	methods = call("GET", "users/credentials", nil, sessionCookie)
	if methods.Code != 200 || !strings.Contains(methods.Body.String(), `"password":true`) ||
		strings.Contains(methods.Body.String(), "hash") {
		t.Fatal("unsafe credential status")
	}
	old := sessionCookie
	start()
	step(cmd{Action: "method", Method: "password"}, "password")
	deny(cmd{Action: "authenticate", Password: password}, 401)
	step(cmd{Action: "recover"}, "email_verification")
	if _, err := db.Exec(
		ctx,
		"UPDATE auth_challenges SET created_at=now()-interval '1 minute'",
	); err != nil {
		t.Fatal(err)
	}
	if !step(cmd{Action: "resend"}, "email_verification").Recovery {
		t.Fatal("lost recovery purpose")
	}
	if mail.subject != "Your Kegryn password reset code" {
		t.Fatalf("unexpected email subject %q", mail.subject)
	}
	if !accept(call("GET", currentPath, nil, flow), "email_verification").Recovery {
		t.Fatal("lost recovery state on resume")
	}
	deny(cmd{Action: "reset", Password: password}, 409)
	step(cmd{Action: "verify", Code: mail.code}, "recovery")
	step(cmd{Action: "reset", Password: password}, "completed")
	if call("GET", "users/me", nil, old).Code != 401 {
		t.Fatal("old session survived recovery")
	}
	resetSession := sessionCookie
	start()
	step(cmd{Action: "method", Method: "password"}, "password")
	deny(cmd{Action: "authenticate", Password: "wrong"}, 401)
	race(cmd{Action: "authenticate", Password: password}, "completed")
	for _, template := range []string{"welcome", "password-created", "password-changed", "password-reset", "new-sign-in"} {
		var count int
		err := db.QueryRow(ctx, `SELECT count(*) FROM email_deliveries WHERE recipient=lower($1) AND template=$2 AND encrypted_data IS NOT NULL AND status='pending'`, email, template).Scan(&count)
		if err != nil || count != 1 {
			t.Fatalf("%s deliveries = %d, err = %v", template, count, err)
		}
	}
	if sessionCookie.Value == resetSession.Value {
		t.Fatal("password sign-in did not issue a fresh session")
	}
	assertNoFlow()
	if call("GET", "auth/sessions", nil, sessionCookie).Code != 200 {
		t.Fatal("listing sessions")
	}
	if call("DELETE", "auth/sessions/current", nil, sessionCookie).Code != 204 ||
		call("GET", "auth/sessions", nil, sessionCookie).Code != 401 {
		t.Fatal("logout failed")
	}
	start()
	step(cmd{Action: "otp"}, "email_verification")
	if mail.subject != "Your Kegryn sign-in code" {
		t.Fatalf("unexpected email subject %q", mail.subject)
	}
	race(cmd{Action: "verify", Code: mail.code}, "completed")
	start()
	step(cmd{Action: "otp"}, "email_verification")
	stale := v
	step(cmd{Action: "identify", Email: "other@example.com"}, "method")
	if request(cmd{Action: "verify", Version: stale, Code: mail.code}, flow).Code != 409 {
		t.Fatal("stale proof accepted")
	}
	step(cmd{Action: "cancel"}, "cancelled")
	assertNoFlow()
	deny(cmd{Action: "method", Method: "password"}, 409)
	start()
	if _, e = db.Exec(
		ctx,
		"UPDATE auth_flows SET created_at=now()-interval '1 hour', expires_at=now()-interval '1 second' WHERE token_hash=$1",
		sessions.Digest(flow.Value),
	); e != nil {
		t.Fatal(e)
	}
	deny(cmd{Action: "otp"}, 410)
	if got := call("GET", currentPath, nil, flow).Code; got != 410 {
		t.Fatalf("expired flow returned %d", got)
	}
	if call("DELETE", "auth/sessions", nil, sessionCookie).Code != 204 ||
		call("GET", "users/me", nil, resetSession).Code != 401 ||
		call("GET", "users/me", nil, sessionCookie).Code != 401 {
		t.Fatal("global logout failed")
	}
	start()
	step(cmd{Action: "method", Method: "password"}, "password")
	step(cmd{Action: "authenticate", Password: password}, "completed")
	checkManagement(t, call, sessionCookie)
	start()
	step(cmd{Action: "method", Method: "password"}, "password")
	step(cmd{Action: "authenticate", Password: password}, "completed")
	if _, e = db.Exec(ctx, "UPDATE users SET disabled_at=now()"); e != nil {
		t.Fatal(e)
	}
	if call("GET", "users/me", nil, sessionCookie).Code != 401 {
		t.Fatal("disabled session accepted")
	}
	start()
	step(cmd{Action: "method", Method: "password"}, "password")
	deny(cmd{Action: "authenticate", Password: password}, 401)

	step(cmd{Action: "start", Email: "resend" + email}, "method")
	step(cmd{Action: "otp"}, "email_verification")
	original := v
	if request(cmd{Action: "resend", Version: v}, flow).Code != 429 {
		t.Fatal("cooldown not enforced")
	}
	if _, e = db.Exec(ctx, "UPDATE auth_challenges SET created_at=now()-interval '1 minute'"); e != nil {
		t.Fatal(e)
	}
	step(cmd{Action: "resend"}, "email_verification")
	var revoked bool
	if e = db.QueryRow(ctx, "SELECT c.revoked_at IS NOT NULL FROM auth_challenges c JOIN auth_flows f ON f.id=c.flow_id WHERE f.token_hash=$1 AND c.flow_version=$2", sessions.Digest(flow.Value), original).
		Scan(&revoked); e != nil ||
		!revoked {
		t.Fatal("resend did not revoke old code", e)
	}
	for range 5 {
		deny(cmd{Action: "verify", Code: "bad"}, 401)
	}
	deny(cmd{Action: "verify", Code: mail.code}, 401)
	step(cmd{Action: "method", Method: "password"}, "password")
	deny(cmd{Action: "verify", Code: mail.code}, 409)
	// A fresh cookie must not reset the per-identifier delivery budget.
	for range 3 {
		step(cmd{Action: "start", Email: "budget" + email}, "method")
		step(cmd{Action: "otp"}, "email_verification")
	}
	for range 2 {
		step(cmd{Action: "start", Email: strings.ToUpper("budget" + email)}, "method")
		step(cmd{Action: "recover"}, "email_verification")
	}
	step(cmd{Action: "start", Email: "budget" + email}, "method")
	if request(cmd{Action: "otp", Version: v}, flow).Code != 429 {
		t.Fatal("delivery limit bypassed")
	}
	// Interleave requests while the provider has the code but has not confirmed it.
	step(cmd{Action: "start", Email: "pending" + email}, "method")
	sending := v
	mail.beforeConfirmation = func() {
		accept(call("GET", currentPath, nil, flow), "email_verification")
		deny(cmd{Action: "verify", Code: mail.code}, 401)
		step(cmd{Action: "method", Method: "password"}, "password")
	}
	late := request(cmd{Action: "otp", Version: sending}, flow)
	mail.beforeConfirmation = nil
	if late.Code != 409 {
		t.Fatal("late confirmation restored a superseded challenge")
	}
	accept(call("GET", currentPath, nil, flow), "password")

	// The client must be able to retry from the committed version after a failed send.
	step(cmd{Action: "start", Email: "retry" + email}, "method")
	mail.fail = true
	failed := request(cmd{Action: "otp", Version: v}, flow)
	mail.fail = false
	var response struct {
		Error string
		Flow  authentication.Result
	}
	if failed.Code != 500 || json.Unmarshal(failed.Body.Bytes(), &response) != nil ||
		response.Error != "delivery_failed" || response.Flow.Version != v+1 ||
		response.Flow.State != "email_verification" || strings.Contains(failed.Body.String(), mail.code) {
		t.Fatal("unsafe or unusable delivery failure response")
	}
	v = response.Flow.Version
	deny(cmd{Action: "verify", Code: mail.code}, 401)
	step(cmd{Action: "resend"}, "email_verification")
	step(cmd{Action: "verify", Code: mail.code}, "registration")

	for _, event := range []struct {
		method string
		route  string
		status int
	}{
		{"POST", "/v1/auth/flows/password", 401},
		{"POST", "/v1/auth/challenges/verify", 401},
		{"POST", "/v1/auth/challenges/resend", 429},
		{"POST", "/v1/auth/challenges", 500},
		{"PUT", "/v1/users/credentials/password", 401},
	} {
		var recorded bool
		err := db.QueryRow(ctx, `SELECT EXISTS (
            SELECT 1 FROM audit_events WHERE action='identity.authentication.failed'
            AND organization_id IS NULL AND actor_id IS NULL
            AND metadata = jsonb_build_object('method', $1::text, 'route', $2::text, 'status', $3::int)
        )`, event.method, event.route, event.status).Scan(&recorded)
		if err != nil || !recorded {
			t.Fatalf("missing sanitized failure audit for %s: %v", event.route, err)
		}
	}
	// A database outage must not be reported as an invalid proof or session.
	db.Close()
	if got := call("GET", currentPath, nil, flow).Code; got != 500 {
		t.Fatalf("flow lookup outage returned %d", got)
	}
	if got := call("GET", "users/me", nil, sessionCookie).Code; got != 500 {
		t.Fatalf("session lookup outage returned %d", got)
	}

}

func checkManagement(
	t *testing.T,
	call func(string, string, any, *http.Cookie) *httptest.ResponseRecorder,
	existing *http.Cookie,
) {
	t.Helper()
	const path = "users/credentials/password"
	profile := call("PATCH", "users/me", map[string]string{"name": "Updated"}, existing)
	if profile.Code != 200 || !strings.Contains(profile.Body.String(), "Updated") {
		t.Fatal("profile update failed")
	}
	if call("PATCH", "users/me", map[string]string{"email": "other@example.com"}, existing).Code != 400 {
		t.Fatal("accepted email overwrite")
	}
	if call("GET", "users/credentials", nil, nil).Code != 401 {
		t.Fatal("anonymous credential access")
	}
	if call(
		"POST",
		path,
		map[string]string{"password": "another example password"},
		existing,
	).Code != 409 {
		t.Fatal("password overwrite")
	}
	if call(
		"PUT",
		path,
		map[string]string{"current_password": "bad", "password": "another example password"},
		existing,
	).Code != 401 {
		t.Fatal("wrong password accepted")
	}
	row := call("GET", "auth/sessions/current", nil, existing)
	var current struct{ ID string }
	if row.Code != 200 || json.Unmarshal(row.Body.Bytes(), &current) != nil || current.ID == "" ||
		strings.Contains(row.Body.String(), "token_hash") {
		t.Fatal("unsafe current session response")
	}
	if call("DELETE", "auth/sessions/"+current.ID, nil, existing).Code != 204 ||
		call("GET", "users/me", nil, existing).Code != 401 {
		t.Fatal("individual revocation failed")
	}
}

func TestCleanupJobs(t *testing.T) {
	db := fresh(t)
	ctx, cancel := context.WithCancel(t.Context())
	_, err := db.Exec(ctx, `
        INSERT INTO users(email,email_verified_at) VALUES ('cleanup@example.com',now());
        INSERT INTO user_sessions(user_id,token_hash,authentication_method,created_at,expires_at)
        SELECT id,repeat(k,64),'email_otp',now()-interval '1 day',now()+age
        FROM users CROSS JOIN (VALUES ('a',interval '-1 hour'),('b',interval '1 hour')) x(k,age);

        INSERT INTO auth_flows(token_hash,created_at,expires_at)
        SELECT repeat(k,64),now()-interval '1 day',now()+age
        FROM (VALUES ('a',interval '-1 hour'),('b',interval '1 hour')) x(k,age);

        INSERT INTO auth_challenges(flow_id,flow_version,purpose,code_digest,key_id,created_at,expires_at,revoked_at)
        SELECT id,n,'email_login',decode(repeat('00',32),'hex'),'test',now()-interval '1 day',
            now()-interval '1 minute',CASE WHEN n=1 THEN now() END
        FROM auth_flows CROSS JOIN generate_series(1,2) n;
    `)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	q := sqlc.New(db)
	var jobs sync.WaitGroup
	jobs.Go(func() { authentication.Service{DB: db}.RunCleanup(ctx) })
	jobs.Go(func() { challenges.RunCleanup(ctx, q) })
	jobs.Go(func() { sessions.Service{Q: q}.RunCleanup(ctx) })
	defer func() { cancel(); jobs.Wait() }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		var clean bool
		err := db.QueryRow(ctx, `SELECT
            (SELECT count(*)=1 AND bool_and(token_hash=repeat('b',64)) FROM user_sessions)
            AND (SELECT count(*)=1 AND bool_and(token_hash=repeat('b',64)) FROM auth_flows)
            AND (SELECT count(*)=1 AND bool_and(flow_version=2) FROM auth_challenges)`).Scan(&clean)
		if err != nil {
			t.Fatal(err)
		}
		if clean {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("cleanup lost live data or retained expired records")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestSupersededRecovery(t *testing.T) {
	db := fresh(t)
	ctx := t.Context()
	const email = "recovery@example.com"
	if _, err := db.Exec(ctx, "INSERT INTO users(email,email_verified_at) VALUES ($1,now())", email); err != nil {
		t.Fatal(err)
	}
	keys, err := challenges.NewKeys(sessions.Token())
	if err != nil {
		t.Fatal(err)
	}
	mail := new(inbox)
	service := newModule(db, "https://console.test", keys, mail.client(t), memory.NewStore()).Auth.Service
	type cmd = authentication.Command
	execute := func(token string, c cmd) authentication.Result {
		t.Helper()
		result, err := service.Execute(ctx, token, c)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	authorize := func(token string) int64 {
		t.Helper()
		flow := execute(token, cmd{Action: "start", Email: email})
		sent := execute(token, cmd{Action: "recover", Version: flow.Version})
		verified := execute(token, cmd{Action: "verify", Version: sent.Version, Code: mail.code})
		if verified.State != "recovery" {
			t.Fatal("expected recovery proof")
		}
		return verified.Version
	}
	first, second := sessions.Token(), sessions.Token()
	stale := authorize(first)
	current := authorize(second)
	completed := execute(second, cmd{Action: "reset", Version: current, Password: "new test password"})
	_, err = service.Execute(ctx, first, cmd{Action: "reset", Version: stale, Password: "stale test password"})
	if !errors.Is(err, recovery.ErrProofRequired) {
		t.Fatalf("stale recovery returned %v", err)
	}
	if _, err := sqlc.New(db).ResolveUserSession(ctx, sqlc.ResolveUserSessionParams{
		TokenHash: sessions.Digest(completed.Session),
	}); err != nil {
		t.Fatal("stale reset revoked the newer session")
	}
}

// Opt in with an authorized mailbox. Provider acceptance does not prove inbox receipt.
func TestLiveReloopOTP(t *testing.T) {
	recipient := os.Getenv("IDENTITY_TEST_RELOOP_TO")
	if recipient == "" {
		t.Skip("set IDENTITY_TEST_RELOOP_TO to send one live OTP")
	}
	client, err := reloop.NewClient(os.Getenv("RELOOP_KEY"), os.Getenv("RELOOP_FROM"))
	if err != nil {
		t.Fatal(err)
	}
	keys, err := challenges.NewKeys(sessions.Token())
	if err != nil {
		t.Fatal(err)
	}
	service := newModule(fresh(t), "https://console.test", keys, client, memory.NewStore()).Auth.Service
	token := sessions.Token()
	flow, err := service.Execute(t.Context(), token, authentication.Command{Action: "start", Email: recipient})
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.Execute(t.Context(), token, authentication.Command{Action: "otp", Version: flow.Version})
	if err != nil {
		t.Fatal("Reloop did not confirm acceptance")
	}
}
