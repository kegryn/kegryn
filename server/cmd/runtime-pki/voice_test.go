package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/emiago/sipgo"
	"github.com/emiago/sipgo/sip"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	pb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	integration "github.com/kegryn/kegryn/server/internal/integrations/runtime"
	"github.com/kegryn/kegryn/server/internal/runtime/sessions"
	"github.com/kegryn/kegryn/server/internal/runtime/signaling"
	"github.com/kegryn/kegryn/server/internal/runtime/transport"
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
	agent, version, tool := uuid.New(), uuid.New(), uuid.New()

	run(`
		INSERT INTO organizations (id, name)
		VALUES ($1, 'fixture')
	`, org)
	run(`
		INSERT INTO agents (id, organization_id, name)
		VALUES ($1, $2, 'agent')
	`, agent, org)
	const models = `{
		"stt": {"provider":"deepgram","model":"test","credential_ref":"ref"},
		"llm": {"provider":"openai","model":"test","credential_ref":"ref"},
		"tts": {"provider":"openai","model":"test","credential_ref":"ref"}
	}`
	run(`
		INSERT INTO agent_versions (
			id, organization_id, agent_id, version, instructions, model_configuration
		) VALUES ($1, $2, $3, 1, 'fixture', $4)
	`, version, org, agent, models)
	run(`
		INSERT INTO calls (id, organization_id, direction, state, from_uri, to_uri)
		VALUES ($1, $2, 'inbound', 'active', 'a', 'b')
	`, call, org)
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

	q := sqlc.New(tx)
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
	transport.RegisterMedia(server, tx, q, worker)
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
	check(sessions.NewRecoveryJob(q).Run(ctx, sqlc.ListRuntimeRecoveryCandidatesParams{BatchSize: 10}))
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
	run(`
		INSERT INTO inbound_voice_versions (phone_number_id, organization_id, agent_version_id)
		VALUES ($1, $2, $3)
	`, number, org, version)
	ready := make(sipgo.ListenReadyCtxValue, 1)
	sipCtx, stopSIP := context.WithCancel(context.WithValue(ctx, sipgo.ListenReadyCtxKey, ready))
	defer stopSIP()
	exited := make(chan error, 1)
	go func() { exited <- signaling.Serve(sipCtx, media) }()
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
