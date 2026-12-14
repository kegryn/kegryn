package actions

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

// openDatabase uses pgx only for schema setup and teardown. The tests run against
// production table definitions and use sqlc for all reads and writes.
func openDatabase(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("RUNTIME_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires RUNTIME_TEST_DATABASE_URL")
	}
	ctx := t.Context()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	schema := "voice_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err = pool.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	})

	for _, name := range []string{
		"001_extensions", "003_create_organizations", "008_create_outbox",
		"009_create_trunks", "011_create_trunk_endpoints", "012_create_phone_numbers", "013_create_calls",
		"021_create_agents", "022_create_agent_tools", "023_create_provider_credentials",
		"024_create_runtime_sessions", "025_create_tool_invocations", "026_external_actions",
	} {
		data, err := os.ReadFile("../../../migrations/" + name + ".sql")
		if err != nil {
			t.Fatal(err)
		}
		ddl := string(data)
		if name == "001_extensions" {
			// Only the timestamp trigger function is needed. Extensions are database-wide.
			_, function, found := strings.Cut(ddl, "CREATE OR REPLACE FUNCTION")
			if !found {
				t.Fatal("missing timestamp trigger function")
			}
			ddl = "CREATE OR REPLACE FUNCTION" + function
		}
		if _, err = pool.Exec(ctx, ddl); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	return pool
}

func createAgent(t *testing.T, q *sqlc.Queries) (uuid.UUID, uuid.UUID, uuid.UUID) {
	t.Helper()
	ctx := t.Context()
	org, err := q.CreateOrganization(ctx, sqlc.CreateOrganizationParams{Name: "Voice test"})
	if err != nil {
		t.Fatal(err)
	}
	agent, err := q.CreateAgent(ctx, sqlc.CreateAgentParams{OrganizationID: org.ID, Name: "Agent", Instructions: "Test"})
	if err != nil {
		t.Fatal(err)
	}
	credential, err := q.CreateProviderCredential(ctx, sqlc.CreateProviderCredentialParams{ID: uuid.New(), OrganizationID: org.ID, Provider: "test", Name: "test", Ciphertext: "test"})
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range []string{"stt", "llm", "tts"} {
		_, err = q.UpsertProviderBinding(ctx, sqlc.UpsertProviderBindingParams{OrganizationID: org.ID, AgentID: agent.ID, Role: role, Provider: "test", Model: "test", CredentialID: credential.ID, VerifiedCiphertext: "test"})
		if err != nil {
			t.Fatal(err)
		}
	}
	instance := uuid.New()
	if err = q.RegisterRuntimeBoot(ctx, sqlc.RegisterRuntimeBootParams{InstanceID: instance, Identity: "worker", Endpoint: "local"}); err != nil {
		t.Fatal(err)
	}
	return org.ID, agent.ID, instance
}

func startSession(t *testing.T, q *sqlc.Queries, org, agent, instance uuid.UUID) uuid.UUID {
	t.Helper()
	ctx := t.Context()
	call, err := q.CreateCall(ctx, sqlc.CreateCallParams{OrganizationID: org, Direction: "inbound", State: "active", FromUri: "from", ToUri: "to"})
	if err != nil {
		t.Fatal(err)
	}
	session, err := q.EnsureRuntimeSession(ctx, sqlc.EnsureRuntimeSessionParams{SessionID: call.ID, CallID: call.ID, OrganizationID: org, AgentID: agent})
	if err != nil {
		t.Fatal(err)
	}
	_, err = q.AdmitRuntimeSession(ctx, sqlc.AdmitRuntimeSessionParams{ID: session.ID, OrganizationID: org, RuntimeInstanceID: &instance, Generation: session.Generation})
	if err != nil {
		t.Fatal(err)
	}
	_, err = q.ActivateRuntimeSession(ctx, sqlc.ActivateRuntimeSessionParams{ID: session.ID, OrganizationID: org, RuntimeInstanceID: &instance, Generation: session.Generation})
	if err != nil {
		t.Fatal(err)
	}
	return session.ID
}
