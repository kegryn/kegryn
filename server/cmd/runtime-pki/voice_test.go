package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/emiago/sipgo"
	"github.com/emiago/sipgo/sip"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	pb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	natsintegration "github.com/kegryn/kegryn/server/internal/integrations/nats"
	integration "github.com/kegryn/kegryn/server/internal/integrations/runtime"
	"github.com/kegryn/kegryn/server/internal/platform/middleware"
	"github.com/kegryn/kegryn/server/internal/platform/outbox"
	runtimeapi "github.com/kegryn/kegryn/server/internal/runtime"
	"github.com/kegryn/kegryn/server/internal/runtime/sessions"
	"github.com/kegryn/kegryn/server/internal/runtime/signaling"
	"github.com/kegryn/kegryn/server/internal/runtime/transport"
	"github.com/kegryn/kegryn/server/internal/security/authn"
	"github.com/kegryn/kegryn/server/internal/security/encryption"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
)

// TestVoiceControl uses an isolated schema and rolls back the entire fixture.
func TestVoiceControl(t *testing.T) {
	dsn := os.Getenv("VOICE_TEST_POSTGRES")
	if dsn == "" {
		t.Skip("requires disposable PostgreSQL and generated Python runtime")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	db, err := pgx.Connect(ctx, dsn)
	check(err)
	defer db.Close(ctx)
	tx, err := db.Begin(ctx)
	check(err)
	defer tx.Rollback(ctx)
	run := func(query string, args ...any) {
		t.Helper()
		_, err := tx.Exec(ctx, query, args...)
		check(err)
	}
	run("CREATE SCHEMA voice_fixture; SET LOCAL search_path=voice_fixture,public")
	files, err := filepath.Glob("../../migrations/*.sql")
	check(err)
	for _, f := range files {
		data, err := os.ReadFile(f)
		check(err)
		run(string(data))
	}
	org, call, sid := uuid.New(), uuid.New(), uuid.New()
	tool, other := uuid.New(), uuid.New()

	run(`
		INSERT INTO organizations (id, name)
		VALUES ($1, 'fixture')
	`, org)
	run("INSERT INTO organizations (id,name) VALUES ($1,'other')", other)
	q := sqlc.New(tx)
	cipher, err := encryption.New(strings.Repeat("A", 43))
	check(err)
	api := testRuntimeAPI(t, runtimeapi.New(tx, q, cipher, nil))
	agent := api(org, "POST", "/agents", `{"name":"agent"}`, 201)
	deepgram := api(
		org,
		"POST",
		"/credentials",
		`{"name":"speech","provider":"deepgram","api_key":"fixture-secret-stt"}`,
		201,
	)
	openai := api(
		org,
		"POST",
		"/credentials",
		`{"name":"language","provider":"openai","api_key":"fixture-secret-llm"}`,
		201,
	)
	api(org, "POST", "/credentials", `{"name":"speech","provider":"deepgram","api_key":"duplicate"}`, 409)
	api(other, "DELETE", "/credentials/"+openai.String(), "", 404)
	api(other, "GET", "/agents/"+agent.String(), "", 404)
	path := "/agents/" + agent.String() + "/versions"
	body := fmt.Sprintf(`{"instructions":"fixture","model_configuration":{
 "stt":{"provider":"deepgram","model":"test","credential_id":"%s"},
 "llm":{"provider":"openai","model":"test","credential_id":"%s"},
 "tts":{"provider":"openai","model":"test","credential_id":"%s"}}}`, deepgram, openai, openai)
	api(other, "POST", path, body, 404)
	api(org, "POST", path, strings.Replace(body, "deepgram", "assemblyai", 1), 404)
	// Fail after inserting the STT binding. No partial version may survive.
	foreign := api(
		other,
		"POST",
		"/credentials",
		`{"name":"language","provider":"openai","api_key":"foreign"}`,
		201,
	)
	api(org, "POST", path, strings.Replace(body, openai.String(), foreign.String(), 1), 404)
	version := api(org, "POST", path, body, 201)
	api(org, "POST", path, strings.Replace(body, "fixture", "second", 1), 201)
	api(org, "GET", path, "", 200)
	versions, err := q.ListAgentVersions(ctx, sqlc.ListAgentVersionsParams{OrganizationID: org, AgentID: agent})
	check(err)
	if len(versions) != 2 || versions[0].Version != 2 || versions[1].ID != version ||
		versions[1].Instructions != "fixture" {
		t.Fatal("publishing changed the previous version")
	}
	savepoint, err := tx.Begin(ctx)
	check(err)
	if _, err := savepoint.Exec(ctx, "UPDATE agent_versions SET instructions='mutated' WHERE id=$1", version); err == nil {
		t.Fatal("published version was mutable")
	}
	check(savepoint.Rollback(ctx))
	savepoint, err = tx.Begin(ctx)
	check(err)
	if _, err := savepoint.Exec(ctx, "DELETE FROM provider_bindings WHERE agent_version_id=$1", version); err == nil {
		t.Fatal("published provider bindings were mutable")
	}
	check(savepoint.Rollback(ctx))
	var bindings int
	check(
		tx.QueryRow(ctx, "SELECT count(*) FROM provider_bindings WHERE agent_version_id=$1", version).
			Scan(&bindings),
	)
	if bindings != 3 {
		t.Fatalf("expected three provider bindings, got %d", bindings)
	}
	run(`
		INSERT INTO calls (id, organization_id, direction, state, from_uri, to_uri)
		VALUES ($1, $2, 'inbound', 'active', 'a', 'b')
	`, call, org)
	// A failed outbox insert must roll back the associated admission.
	run("ALTER TABLE outbox_events ADD CONSTRAINT reject_pending CHECK (subject <> 'runtime.session.pending')")
	err = sessions.Ensure(ctx, tx, sqlc.EnsureRuntimeSessionParams{
		SessionID: sid, OrganizationID: org, CallID: call, AgentVersionID: version,
	})
	if err == nil {
		t.Fatal("outbox failure was ignored")
	}
	var exists bool
	check(tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM runtime_sessions WHERE id=$1)", sid).Scan(&exists))
	if exists {
		t.Fatal("session persisted without its event")
	}
	run("ALTER TABLE outbox_events DROP CONSTRAINT reject_pending")
	run(`
		INSERT INTO tools (id, organization_id, name)
		VALUES ($1, $2, 'call_status')
	`, tool, org)
	run(`
		INSERT INTO agent_tools (
		    organization_id, agent_version_id, tool_id, operation, input_schema, configuration
		)
		VALUES ($1, $2, $3, 'read', '{}', '{}')
	`, org, version, tool)

	store := testStore(t)
	check(store.reconcile(time.Now()))
	server, err := transport.New(store.goCA, store.controlServer, q)
	check(err)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	check(err)
	defer listener.Close()
	target := listener.Addr().String()
	cmd := exec.CommandContext(
		ctx,
		"runtime/.venv/bin/python",
		"-m",
		"runtime.tests.control_worker",
		filepath.Dir(store.authority),
		target,
	)
	cmd.Dir = "../../.."
	cmd.Stderr = os.Stderr
	out, err := cmd.StdoutPipe()
	check(err)
	check(cmd.Start())
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	scanner := bufio.NewScanner(out)
	if !scanner.Scan() {
		t.Fatal("worker did not start")
	}
	cfg := integration.DefaultConfig("127.0.0.1:" + scanner.Text())
	cfg.ServerName = "runtime"
	cfg.CAFile = store.goCA
	cfg.CertFile = store.client
	cfg.KeyFile = store.client
	worker, err := integration.New(cfg)
	check(err)
	defer worker.Close()

	module := runtimeapi.New(tx, q, cipher, []*integration.Client{worker})
	transport.RegisterMedia(server, tx, q, module.Sessions)
	api = testRuntimeAPI(t, module)
	go server.Serve(listener)
	defer server.Stop()
	dial := func(file string) *grpc.ClientConn {
		ca, err := os.ReadFile(store.goCA)
		check(err)
		roots := x509.NewCertPool()
		roots.AppendCertsFromPEM(ca)
		pair, err := tls.LoadX509KeyPair(file, file)
		check(err)
		conn, err := grpc.NewClient(
			target,
			grpc.WithNoProxy(),
			grpc.WithTransportCredentials(
				credentials.NewTLS(
					&tls.Config{
						ServerName:   "server",
						RootCAs:      roots,
						Certificates: []tls.Certificate{pair},
						MinVersion:   tls.VersionTLS13,
					},
				),
			),
		)
		check(err)
		t.Cleanup(func() { conn.Close() })
		return conn
	}
	media := pb.NewMediaControlServiceClient(dial(store.mediaClient))
	control := pb.NewControlPlaneServiceClient(dial(store.controlClient))
	relay, err := net.ListenPacket("udp4", "127.0.0.1:30081")
	check(err)
	defer relay.Close()
	req := &pb.AttachRequest{
		OrganizationId: org.String(),
		CallId:         call.String(),
		AgentVersionId: version.String(),
		SessionId:      sid.String(),
		RelayPort:      30081,
	}
	response, err := media.Attach(ctx, req)
	check(err)
	retry, err := media.Attach(ctx, req)
	check(err)
	if retry.LocalPort != response.LocalPort {
		t.Fatal("retry opened second leg")
	}
	checkAudioRoundTrip(t, relay, response.LocalPort)

	digest := sha256.Sum256([]byte("{}"))
	auth := &pb.AuthorizeToolRequest{
		CallId:            call.String(),
		AgentId:           version.String(),
		SessionId:         sid.String(),
		SessionGeneration: 1,
		ToolName:          "call_status",
		Operation:         "read",
		ArgumentsDigest:   digest[:],
		TaskId:            "task",
	}
	if _, err := pb.NewControlPlaneServiceClient(dial(store.probe)).AuthorizeTool(ctx, auth); status.Code(
		err,
	) != codes.PermissionDenied {
		t.Fatal("probe", err)
	}
	grant, err := control.AuthorizeTool(ctx, auth)
	check(err)
	execute := &pb.ExecuteToolRequest{Token: grant.Token, Arguments: []byte("{}")}
	result, err := control.ExecuteTool(ctx, execute)
	check(err)
	if string(result.Result) != `{"state":"active"}` {
		t.Fatal(string(result.Result))
	}
	if _, err := control.ExecuteTool(ctx, execute); status.Code(err) != codes.PermissionDenied {
		t.Fatal("replay", err)
	}
	auth.TaskId = "late"
	late, err := control.AuthorizeTool(ctx, auth)
	check(err)
	run("UPDATE calls SET state='completed',ended_at=now() WHERE id=$1", call)
	execute.Token = late.Token
	if _, err := control.ExecuteTool(ctx, execute); status.Code(err) != codes.PermissionDenied {
		t.Fatal("ended call", err)
	}
	sessionPath := "/sessions/" + sid.String()
	api(other, "GET", sessionPath, "", 404)
	api(other, "POST", sessionPath+"/stop", `{"generation":1}`, 404)
	api(org, "POST", sessionPath+"/stop", `{"generation":2}`, 409)
	api(org, "POST", sessionPath+"/stop", `{"generation":1}`, 200)
	stop := &pb.DetachRequest{SessionId: sid.String(), OrganizationId: org.String(), Generation: 1}
	for range 2 {
		_, err := media.Detach(ctx, stop)
		check(err)
	}
	t.Logf("PCMU round trip on port %d", response.LocalPort)

	// A pending call has no worker to notify. A lost boot cannot renew.
	pending, orphan := uuid.New(), uuid.New()
	run(`
		INSERT INTO runtime_sessions (id, organization_id, call_id, agent_version_id)
		VALUES ($1, $2, $3, $4)
	`, pending, org, call, version)
	lostCall := uuid.New()
	run(`
		INSERT INTO calls (id, organization_id, direction, state, from_uri, to_uri)
		VALUES ($1, $2, 'inbound', 'active', 'a', 'b')
	`, lostCall, org)
	run(`
		INSERT INTO runtime_sessions (
		    id, organization_id, call_id, agent_version_id, runtime_instance_id, state, updated_at
		)
		SELECT $1, $2, $3, $4, runtime_instance_id, 'active', now() - interval '1 minute'
		FROM runtime_sessions
		WHERE id = $5
	`, orphan, org, lostCall, version, sid)
	check(sessions.NewRecoveryJob(tx, q).Run(ctx, sqlc.ListRuntimeRecoveryCandidatesParams{BatchSize: 10}))
	for id, want := range map[uuid.UUID]string{pending: "cancelled", orphan: "failed"} {
		row, err := q.GetRuntimeSession(ctx, sqlc.GetRuntimeSessionParams{ID: id, OrganizationID: org})
		check(err)
		if row.State != want || row.Generation != 2 {
			t.Fatal("unfenced", id, row.State, row.Generation)
		}
	}

	// A second call starts with an actual SIP INVITE on the loopback listener.
	trunk, number := uuid.New(), uuid.New()
	run(`
		INSERT INTO trunks (id, organization_id, name, inbound_enabled)
		VALUES ($1, $2, 'local', true)
	`, trunk, org)
	run(`
		INSERT INTO phone_numbers (id, organization_id, number, country_code, trunk_id)
		VALUES ($1, $2, '+12025550123', 'US', $3)
	`, number, org, trunk)
	route := "/numbers/" + number.String() + "/route"
	binding := fmt.Sprintf(`{"agent_version_id":"%s"}`, version)
	api(other, "PUT", route, binding, 404)
	api(org, "PUT", route, binding, 200)
	api(other, "DELETE", route, "", 404)
	api(org, "GET", route, "", 200)
	ready := make(sipgo.ListenReadyCtxValue, 1)
	sipCtx, stopSIP := context.WithCancel(context.WithValue(ctx, sipgo.ListenReadyCtxKey, ready))
	defer stopSIP()
	exited := make(chan error, 1)
	observed := &observedMedia{MediaControlServiceClient: media, ended: make(chan error, 1)}
	go func() { exited <- signaling.Serve(sipCtx, observed) }()
	select {
	case <-ready:
	case err := <-exited:
		t.Fatal(err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	ua, err := sipgo.NewUA()
	check(err)
	defer ua.Close()
	caller, err := sipgo.NewClient(ua, sipgo.WithClientHostname("127.0.0.1"))
	check(err)
	dialogs := sipgo.NewDialogClientCache(
		caller,
		sip.ContactHeader{
			Address: sip.Uri{Scheme: "sip", Host: "127.0.0.1", Port: 5069, User: "fixture"},
		},
	)
	offer := []byte(
		"v=0\r\n" +
			"o=fixture 1 1 IN IP4 172.30.9.10\r\n" +
			"s=test\r\n" +
			"c=IN IP4 172.30.9.10\r\n" +
			"t=0 0\r\n" +
			"m=audio 30081 RTP/AVP 0\r\n" +
			"a=ptime:20\r\n",
	)
	dialog, err := dialogs.Invite(
		ctx,
		sip.Uri{Scheme: "sip", User: trunk.String() + ".+12025550123", Host: "127.0.0.1", Port: 5070},
		offer,
		sip.NewHeader("Content-Type", "application/sdp"),
	)
	check(err)
	defer dialog.Close()
	check(dialog.WaitAnswer(ctx, sipgo.AnswerOptions{}))
	check(dialog.Ack(ctx))
	_, audio, ok := strings.Cut(string(dialog.InviteResponse.Body()), "m=audio ")
	if !ok {
		t.Fatal("missing SDP")
	}
	var port uint32
	_, err = fmt.Sscan(audio, &port)
	check(err)
	checkAudioRoundTrip(t, relay, port)
	check(dialog.Bye(ctx))
	select {
	case err := <-observed.ended:
		check(err)
	case <-time.After(3 * time.Second):
		t.Fatal("BYE did not terminate session")
	}
	var count int
	check(tx.QueryRow(ctx, `SELECT count(*) FROM outbox_events e
 JOIN runtime_sessions s ON e.aggregate_id=s.id
 WHERE s.id=s.call_id AND s.state='completed' AND e.subject='runtime.usage.recorded'
 AND e.payload->>'organization_id'=$1 AND e.payload ? 'duration_ms'`, org.String()).Scan(&count))
	if count != 1 {
		t.Fatalf("terminal usage events: %d", count)
	}
	api(org, "DELETE", route, "", 204)
	api(org, "DELETE", "/credentials/"+openai.String(), "", 204)
	api(org, "POST", path, body, 404)
	var erased bool
	check(
		tx.QueryRow(ctx, "SELECT ciphertext = '' AND revoked_at IS NOT NULL FROM provider_credentials WHERE id=$1", openai).
			Scan(&erased),
	)
	if !erased {
		t.Fatal("revocation retained key material")
	}
	revokedCall := uuid.New()
	run(`INSERT INTO calls (id, organization_id, direction, state, from_uri, to_uri)
 VALUES ($1,$2,'inbound','active','a','b')`, revokedCall, org)
	req.CallId, req.SessionId = revokedCall.String(), uuid.NewString()
	if _, err := media.Attach(ctx, req); status.Code(err) != codes.Unavailable {
		t.Fatal("revoked credential admitted", err)
	}
	verifyRuntimeEvents(t, ctx, q, sid)
	t.Logf("SIP INVITE, ACK, tool-backed audio and BYE on port %d", port)
}

func checkAudioRoundTrip(t *testing.T, relay net.PacketConn, port uint32) {
	t.Helper()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	t.Logf("sending audio to %d", port)
	speech := os.Getenv("VOICE_TEST_PCMU")
	if speech != "" {
		audio, err := os.ReadFile(speech)
		check(err)
		start := time.Now()
		for i := 0; i+160 <= len(audio); i += 160 {
			packet := make([]byte, 172)
			packet[0] = 128
			binary.BigEndian.PutUint16(packet[2:], uint16(i/160))
			binary.BigEndian.PutUint32(packet[4:], uint32(i))
			copy(packet[12:], audio[i:i+160])
			_, err := relay.WriteTo(
				packet,
				&net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: int(port)},
			)
			check(err)
			time.Sleep(time.Until(start.Add(time.Duration(i/160+1) * 20 * time.Millisecond)))
		}
	} else {
		for _, seq := range []uint16{0, 2, 1} {
			packet := make([]byte, 172)
			packet[0] = 128
			binary.BigEndian.PutUint16(packet[2:], seq)
			if seq != 0 {
				for i := 12; i < len(packet); i++ {
					packet[i] = 255
				}
			}
			_, err := relay.WriteTo(packet, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: int(port)})
			check(err)
		}
	}
	check(relay.SetReadDeadline(time.Now().Add(3 * time.Second)))
	buf := make([]byte, 2048)
	n, from, err := relay.ReadFrom(buf)
	check(err)
	if from.(*net.UDPAddr).Port != int(port) || n != 172 || buf[12] == 255 {
		t.Fatal("invalid RTP response")
	}
}

// Wait for the server-side BYE callback before reusing the fixture transaction.
type observedMedia struct {
	pb.MediaControlServiceClient
	ended chan error
}

func (m *observedMedia) ObserveInbound(
	ctx context.Context,
	in *pb.InboundEvent,
	opts ...grpc.CallOption,
) (*pb.InboundStatus, error) {
	result, err := m.MediaControlServiceClient.ObserveInbound(ctx, in, opts...)
	if in.Ended {
		m.ended <- err
	}
	return result, err
}

type ownerMembership struct{}

func (ownerMembership) GetOrganizationMember(
	context.Context,
	sqlc.GetOrganizationMemberParams,
) (sqlc.OrganizationMember, error) {
	return sqlc.OrganizationMember{Role: "owner"}, nil
}

func testRuntimeAPI(
	t *testing.T,
	module *runtimeapi.Module,
) func(uuid.UUID, string, string, string, int) uuid.UUID {
	router := chi.NewRouter()
	orgs := middleware.NewOrganizationMiddleware(ownerMembership{})
	access := func(resource string) func(http.Handler) http.Handler {
		return func(next http.Handler) http.Handler { return orgs.Require(orgs.RequireAccess(resource)(next)) }
	}
	runtimeapi.RegisterRoutes(router, module, access, access)
	principal := authn.Principal{
		Subject:    authn.Subject{ID: uuid.New(), Type: authn.SubjectUser},
		Credential: authn.Credential{Type: authn.CredentialBFFAssertion},
	}
	return func(org uuid.UUID, method, path, body string, want int) uuid.UUID {
		t.Helper()
		req := httptest.NewRequestWithContext(
			authn.WithPrincipal(t.Context(), principal),
			method,
			"/runtime"+path,
			strings.NewReader(body),
		)
		req.Header.Set("X-Organization-ID", org.String())
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if strings.Contains(w.Body.String(), "fixture-secret") || strings.Contains(w.Body.String(), "ciphertext") {
			t.Fatal("credential leaked")
		}
		if w.Code != want {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, w.Code, want, w.Body)
		}
		if want != 201 {
			return uuid.Nil
		}
		var response struct{ Data struct{ ID uuid.UUID } }
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil || response.Data.ID == uuid.Nil {
			t.Fatal("missing resource id", err)
		}
		return response.Data.ID
	}
}

func verifyRuntimeEvents(t *testing.T, ctx context.Context, q *sqlc.Queries, sid uuid.UUID) {
	t.Helper()
	events, err := q.ListPendingEvents(ctx, sqlc.ListPendingEventsParams{LimitCount: 100})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]int{}
	for _, event := range events {
		if event.AggregateID == sid {
			seen[event.Subject]++
			if strings.Contains(string(event.Payload), "fixture-secret") {
				t.Fatal("secret in outbox")
			}
		}
	}
	for _, subject := range []string{"runtime.session.pending", "runtime.session.starting", "runtime.session.active", "runtime.session.stopping", "runtime.session.completed", "runtime.usage.recorded"} {
		if seen[subject] != 1 {
			t.Fatalf("expected one %s, got %v", subject, seen)
		}
	}
	url := os.Getenv("VOICE_TEST_NATS")
	if url == "" {
		return
	}
	client, err := natsintegration.New(ctx, natsintegration.DefaultConfig(url))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	limits := natsintegration.DefaultStreamLimits()
	limits.JobsMaxBytes, limits.EventsMaxBytes, limits.DLQMaxBytes = 1<<20, 1<<20, 1<<20
	if err := client.Provision(ctx, limits); err != nil {
		t.Fatal(err)
	}
	publisher := outbox.NewPublisher(client)
	for _, event := range events {
		if event.AggregateID != sid {
			continue
		}
		if err := publisher.Publish(ctx, event); err != nil {
			t.Fatal(err)
		}
	}
	js, err := client.JetStream()
	if err != nil {
		t.Fatal(err)
	}
	stream, err := js.Stream(ctx, natsintegration.EventsStreamName)
	if err != nil {
		t.Fatal(err)
	}
	for subject := range seen {
		msg, err := stream.GetLastMsgForSubject(ctx, natsintegration.EventsSubjectPrefix+subject)
		if err != nil {
			t.Fatal(err)
		}
		if msg.Header.Get(natsintegration.AggregateIDHeader) != sid.String() {
			t.Fatal("unexpected event owner", subject)
		}
	}
	t.Log("JetStream lifecycle and usage verified")
}
