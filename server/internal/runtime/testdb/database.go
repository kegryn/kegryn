// Package testdb creates an isolated schema for runtime integration tests.
package testdb

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/database/sqlc/fixtures"
)

// Open uses pgx only for schema setup and teardown. The tests run against
// production table definitions and use sqlc for all reads and writes.
func Open(t *testing.T) *pgxpool.Pool {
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

func SeedAgent(t *testing.T, db sqlc.DBTX, org, agent, instance uuid.UUID) {
	t.Helper()
	if err := fixtures.New(db).SeedVoiceAgent(t.Context(), fixtures.SeedVoiceAgentParams{
		OrganizationID: org, AgentID: agent,
	}); err != nil {
		t.Fatal(err)
	}
	if err := sqlc.New(db).RegisterRuntimeBoot(t.Context(), sqlc.RegisterRuntimeBootParams{
		InstanceID: instance, Identity: "worker", Endpoint: "local",
	}); err != nil {
		t.Fatal(err)
	}
}

func StartSession(t *testing.T, db sqlc.DBTX, org, agent, instance, session uuid.UUID) {
	t.Helper()
	if err := fixtures.New(db).SeedActiveSession(t.Context(), fixtures.SeedActiveSessionParams{
		OrganizationID: org, AgentID: agent, InstanceID: instance, SessionID: session,
	}); err != nil {
		t.Fatal(err)
	}
}
