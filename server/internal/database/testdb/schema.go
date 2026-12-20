// Package testdb prepares isolated PostgreSQL schemas for integration tests.
package testdb

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Open applies schema DDL from the migration files. Test data uses sqlc.
func Open(t *testing.T, dsn, dir string) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	must(err)
	schema := "test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	cfg.ConnConfig.RuntimeParams["search_path"] = schema + ",public"
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	must(err)
	t.Cleanup(db.Close)
	_, err = db.Exec(ctx, "CREATE SCHEMA "+schema)
	must(err)
	t.Cleanup(func() {
		_, err := db.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
		if err != nil {
			t.Error(err)
		}
	})
	migrate(t, db, dir)
	return db
}

// Fresh creates a disposable database for packages that need independent extensions.
func Fresh(t *testing.T, dir string) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("IDENTITY_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set IDENTITY_TEST_DATABASE_URL")
	}
	return FreshWithDSN(t, dsn, dir)
}

// FreshWithDSN isolates database-wide extensions from concurrent test packages.
func FreshWithDSN(t *testing.T, dsn, dir string) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	admin, e := pgx.Connect(ctx, dsn)
	if e != nil {
		t.Fatal(e)
	}
	name := "test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, e = admin.Exec(ctx, "CREATE DATABASE "+name); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		_, err := admin.Exec(ctx, "DROP DATABASE "+name)
		if err != nil {
			t.Error(err)
		}
		admin.Close(ctx)
	})
	cfg, e := pgxpool.ParseConfig(dsn)
	if e != nil {
		t.Fatal(e)
	}
	cfg.ConnConfig.Database = name
	db, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(db.Close)
	migrate(t, db, dir)
	return db
}

func migrate(t *testing.T, db *pgxpool.Pool, dir string) {
	t.Helper()
	ctx := context.Background()
	files, e := filepath.Glob(filepath.Join(dir, "*.sql"))
	if e != nil || len(files) == 0 {
		t.Fatal("missing migrations")
	}
	for _, f := range files {
		b, e := os.ReadFile(f)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = db.Exec(ctx, string(b)); e != nil {
			t.Fatalf("%s: %v", f, e)
		}
	}
}
