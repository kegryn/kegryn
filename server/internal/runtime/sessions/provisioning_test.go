package sessions

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/runtime/agents"
	"github.com/kegryn/kegryn/server/internal/runtime/providers"
	"github.com/kegryn/kegryn/server/internal/security/encryption"
)

type catalogTransport struct{ status int }

func (c *catalogTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	body := `{"data":[{"id":"gpt-4o"},{"id":"tts-1"}]}`
	switch r.Header.Get("Authorization") {
	case "Bearer limited":
		body = `{"data":[{"id":"gpt-4o"}]}`
	case "Token speech":
		if r.URL.Path == "/v1/projects" {
			body = `{"projects":[{"project_id":"0163ffce-d11a-4684-981b-192cb270d522"}]}`
		} else {
			body = `{"stt":[{"name":"nova-3","streaming":true}]}`
		}
	case "Bearer original", "Bearer replacement":
	default:
		return nil, errors.New("unexpected credential")
	}
	return &http.Response{StatusCode: c.status, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestProvisioningToAdmission(t *testing.T) {
	db := testDatabase(t)
	ctx := t.Context()
	q := sqlc.New(db)
	transport := &catalogTransport{status: 200}
	previous := http.DefaultTransport
	http.DefaultTransport = transport
	t.Cleanup(func() { http.DefaultTransport = previous })
	cipher, err := encryption.New(strings.Repeat("A", 43))
	check(t, err)
	keys := providers.NewService(providers.NewRepository(db, q), cipher)
	svc := agents.NewService(agents.NewRepository(db, q), keys)
	org, other, call := uuid.New(), uuid.New(), uuid.New()
	_, err = db.Exec(ctx, "INSERT INTO organizations(id,name) VALUES($1,'one'),($2,'two')", org, other)
	check(t, err)
	create := func(provider, key string) uuid.UUID {
		row, err := keys.CreateCredential(
			ctx,
			org,
			providers.CredentialRequest{Name: provider, Provider: provider, Key: key},
		)
		check(t, err)
		return row.ID
	}
	speech := create("deepgram", "speech")
	ai := create("openai", "original")
	if err := keys.Rotate(ctx, other, ai, "replacement"); err == nil {
		t.Fatal("cross-tenant rotation")
	}
	if err := keys.Revoke(ctx, other, ai); err == nil {
		t.Fatal("cross-tenant revocation")
	}
	cfg := providers.ModelConfiguration{
		STT: providers.ModelReference{Provider: "deepgram", Model: "nova-3", CredentialID: speech.String()},
		LLM: providers.ModelReference{Provider: "openai", Model: "gpt-4o", CredentialID: ai.String()},
		TTS: providers.ModelReference{Provider: "openai", Model: "tts-1", CredentialID: ai.String()},
	}
	models, err := json.Marshal(cfg)
	check(t, err)
	name, prompt := "agent", "hello"
	req := agents.SaveRequest{Name: &name, Instructions: &prompt, Models: models}
	if _, err := svc.Save(ctx, other, uuid.Nil, req); err == nil {
		t.Fatal("cross-tenant binding")
	}
	agent, err := svc.Save(ctx, org, uuid.Nil, req)
	check(t, err)
	ready := func(want bool) {
		t.Helper()
		row, err := q.GetAgent(ctx, sqlc.GetAgentParams{ID: agent.ID, OrganizationID: org})
		check(t, err)
		if row.Ready != want {
			t.Fatalf("ready = %v, want %v", row.Ready, want)
		}
	}
	ready(true)
	disabled, active := "disabled", "active"
	_, err = svc.Save(ctx, org, agent.ID, agents.SaveRequest{Status: &disabled})
	check(t, err)
	ready(false)
	transport.status = 503
	if _, err = svc.Save(ctx, org, agent.ID, agents.SaveRequest{Status: &active}); err == nil {
		t.Fatal("activated without verifying stored models")
	}
	ready(false)
	transport.status = 200
	_, err = svc.Save(ctx, org, agent.ID, agents.SaveRequest{Status: &active})
	check(t, err)
	ready(true)
	if err := keys.Rotate(ctx, org, ai, "limited"); err == nil {
		t.Fatal("accepted replacement without TTS access")
	}
	resolve := func(want string) {
		key, err := keys.Resolve(ctx, org, cfg.LLM)
		check(t, err)
		if key != want {
			t.Fatal("unexpected key after rotation")
		}
	}
	resolve("original")
	check(t, keys.VerifyModels(ctx, org, &cfg))
	check(t, keys.Rotate(ctx, org, ai, "replacement"))
	resolve("replacement")
	tx, err := db.Begin(ctx)
	check(t, err)
	defer tx.Rollback(ctx)
	err = providers.BindAgent(ctx, q.WithTx(tx), org, agent.ID, cfg)
	check(t, tx.Rollback(ctx))
	if err == nil {
		t.Fatal("accepted bindings verified before rotation")
	}
	transport.status = 503
	if err := keys.Verify(ctx, org, ai); err == nil {
		t.Fatal("accepted outage")
	}
	ready(true)
	transport.status = 401
	if err := keys.Verify(ctx, org, ai); err == nil {
		t.Fatal("accepted rejected key")
	}
	ready(false)
	transport.status = 200
	check(t, keys.Verify(ctx, org, ai))
	ready(true)
	check(t, keys.Revoke(ctx, org, ai))
	ready(false)
	if _, err := keys.Resolve(ctx, org, cfg.LLM); err == nil {
		t.Fatal("resolved revoked key")
	}
	if err := keys.Rotate(ctx, org, ai, "original"); err == nil {
		t.Fatal("resurrected revoked key")
	}
	_, err = db.Exec(ctx, `INSERT INTO calls(id,organization_id,direction,state,from_uri,to_uri)
        VALUES($1,$2,'inbound','active','a','b')`, call, org)
	check(t, err)
	params := sqlc.EnsureRuntimeSessionParams{
		SessionID:      call,
		CallID:         call,
		OrganizationID: org,
		AgentID:        agent.ID,
	}
	if _, err := q.EnsureRuntimeSession(ctx, params); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("revoked admission: %v", err)
	}
	replacement := create("openai", "replacement")
	cfg.LLM.CredentialID = replacement.String()
	cfg.TTS.CredentialID = replacement.String()
	req.Models, err = json.Marshal(cfg)
	check(t, err)
	_, err = svc.Save(ctx, org, agent.ID, req)
	check(t, err)
	ready(true)
	_, err = q.EnsureRuntimeSession(ctx, params)
	check(t, err)
}
