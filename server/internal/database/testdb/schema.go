// Package testdb prepares isolated PostgreSQL schemas for integration tests.
package testdb

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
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
	files, err := filepath.Glob(filepath.Join(dir, "*.sql"))
	must(err)
	if len(files) == 0 {
		t.Fatal("no migrations found")
	}
	for _, path := range files {
		data, err := os.ReadFile(path)
		must(err)
		_, err = db.Exec(ctx, string(data))
		must(err)
	}
	return db
}
