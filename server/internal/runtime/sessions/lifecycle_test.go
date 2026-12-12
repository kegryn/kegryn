package sessions

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	pb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	integration "github.com/kegryn/kegryn/server/internal/integrations/runtime"
	"github.com/kegryn/kegryn/server/internal/runtime/placement"
	"github.com/kegryn/kegryn/server/internal/runtime/providers"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type worker struct {
	id      uuid.UUID
	failure error
	starts  atomic.Int32
}

func (w *worker) Endpoint() string { return "localhost:50051" }

func (w *worker) GetStatus(context.Context) (integration.Status, error) {
	return integration.Status{
		InstanceID:            w.id.String(),
		RuntimeConfigured:     true,
		MediaBridgeConfigured: true,
		Available:             1,
	}, nil
}

func (w *worker) StartSession(
	_ context.Context,
	r *pb.StartSessionRequest,
) (*pb.StartSessionResponse, error) {
	w.starts.Add(1)
	if w.failure != nil {
		return nil, w.failure
	}
	return &pb.StartSessionResponse{Generation: r.Generation, LocalPort: 1234}, nil
}

func (w *worker) StopSession(_ context.Context, r *pb.StopSessionRequest) (*pb.StopSessionResponse, error) {
	return &pb.StopSessionResponse{Generation: r.Generation}, nil
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// Use an isolated migrated schema so concurrent requests use real transactions.
func testDatabase(t *testing.T) *pgxpool.Pool {
	url := os.Getenv("RUNTIME_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set RUNTIME_TEST_DATABASE_URL to run PostgreSQL lifecycle tests")
	}
	cfg, err := pgxpool.ParseConfig(url)
	check(t, err)
	schema := "sessions_" + uuid.New().String()[:8]
	cfg.ConnConfig.RuntimeParams["search_path"] = schema + ",public"
	db, err := pgxpool.NewWithConfig(t.Context(), cfg)
	check(t, err)
	t.Cleanup(db.Close)
	_, err = db.Exec(t.Context(), "CREATE SCHEMA "+schema)
	check(t, err)
	t.Cleanup(func() {
		_, err := db.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		check(t, err)
	})
	files, err := filepath.Glob("../../../migrations/*.sql")
	check(t, err)
	for _, file := range files {
		data, err := os.ReadFile(file)
		check(t, err)
		_, err = db.Exec(t.Context(), string(data))
		check(t, err)
	}
	return db
}

func pending(t *testing.T, db *pgxpool.Pool, ageSeconds int) sqlc.RuntimeSession {
	org, id, agent := uuid.New(), uuid.New(), uuid.New()
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := db.Exec(t.Context(), query, args...)
		check(t, err)
	}
	exec("INSERT INTO organizations(id,name) VALUES($1,'test')", org)
	exec("INSERT INTO agents(id,organization_id,name,instructions) VALUES($1,$2,'agent','hello')", agent, org)
	exec(`INSERT INTO calls(id,organization_id,direction,state,from_uri,to_uri,sip_call_id,answered_at)
        VALUES($1,$2,'inbound','active','a','b',$3,now())`, id, org, id.String())
	exec(
		`INSERT INTO runtime_sessions(id,organization_id,call_id,agent_id,instructions,model_configuration,allow_call_status,updated_at)
        VALUES($1,$2,$1,$3,'hello','{
            "stt":{"provider":"deepgram","model":"nova","credential_ref":"key"},
            "llm":{"provider":"openai","model":"mini","credential_ref":"key"},
            "tts":{"provider":"openai","model":"voice","credential_ref":"key"}
        }',false,now()-make_interval(secs => $4))`,
		id,
		org,
		agent,
		ageSeconds,
	)
	row, err := sqlc.New(db).
		GetRuntimeSession(t.Context(), sqlc.GetRuntimeSessionParams{ID: id, OrganizationID: org})
	check(t, err)
	return row
}

func TestAdmissionAndRecovery(t *testing.T) {
	db := testDatabase(t)
	ctx := t.Context()
	q := sqlc.New(db)
	repo := NewRepository(db, q)
	sweep := func() {
		check(t, NewRecoveryJob(db, q).Run(ctx, sqlc.ListRuntimeRecoveryCandidatesParams{BatchSize: 100}))
	}
	assertState := func(row sqlc.RuntimeSession, state string, generation int64) {
		t.Helper()
		got, err := repo.Get(ctx, row.OrganizationID.String(), row.ID.String())
		check(t, err)
		if got.State != state || got.Generation != generation {
			t.Fatalf(
				"got %s generation %d, want %s generation %d",
				got.State,
				got.Generation,
				state,
				generation,
			)
		}
	}
	expired := pending(t, db, 31)
	fresh := pending(t, db, 0)
	boot := &worker{id: uuid.New()}
	attempted := NewController(db, q, placement.NewService([]*worker{boot}), providers.NewService(nil, nil))
	if _, err := attempted.Start(ctx, expired, 12000); !errors.Is(err, ErrConflict) ||
		boot.starts.Load() != 0 {
		t.Fatal("expired pending session admitted before recovery")
	}
	sweep()
	assertState(expired, "failed", 2)
	assertState(fresh, "pending", 1)

	full := status.Error(codes.ResourceExhausted, "worker full")
	first := &worker{id: uuid.New(), failure: full}
	second := &worker{id: uuid.New()}
	controller := NewController(
		db,
		q,
		placement.NewService([]*worker{first, second}),
		providers.NewService(nil, nil),
	)
	response, err := controller.Start(ctx, fresh, 12000)
	check(t, err)
	if response.Generation != 2 || first.starts.Load() != 1 || second.starts.Load() != 1 {
		t.Fatal("admission did not move to second boot")
	}
	assertState(fresh, "active", 2)
	if err := controller.Stop(ctx, fresh.OrganizationID.String(), fresh.ID.String(), 1); !errors.Is(
		err,
		ErrConflict,
	) {
		t.Fatal("stale stop accepted")
	}
	_, err = repo.FinishInbound(ctx, fresh.ID, fresh.ID.String())
	check(t, err)
	sweep()
	assertState(fresh, "stopping", 2)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if err := controller.Stop(ctx, fresh.OrganizationID.String(), fresh.ID.String(), 2); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	sweep()
	assertState(fresh, "completed", 2)
	var count int
	check(
		t,
		db.QueryRow(ctx, `SELECT count(*) FROM outbox_events WHERE aggregate_id=$1 AND subject='runtime.usage.recorded'`, fresh.ID).
			Scan(&count),
	)
	if count != 1 {
		t.Fatalf("got %d usage events", count)
	}
}

func TestAdmissionRetryLimits(t *testing.T) {
	db := testDatabase(t)
	for _, tc := range []struct {
		name     string
		failure  error
		attempts int
	}{
		{"full", status.Error(codes.ResourceExhausted, "worker full"), 3},
		{"transport limit", status.Error(codes.ResourceExhausted, "message too large"), 1},
		{"lost reply", status.Error(codes.DeadlineExceeded, "timeout"), 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row := pending(t, db, 0)
			workers := make([]*worker, 5)
			for i := range workers {
				workers[i] = &worker{id: uuid.New(), failure: tc.failure}
			}
			q := sqlc.New(db)
			c := NewController(db, q, placement.NewService(workers), providers.NewService(nil, nil))
			if _, err := c.Start(t.Context(), row, 12000); err == nil {
				t.Fatal("unexpected success")
			}
			var attempts int
			for _, w := range workers {
				attempts += int(w.starts.Load())
			}
			if attempts != tc.attempts {
				t.Fatalf("got %d attempts", attempts)
			}
			got, err := NewRepository(db, q).Get(t.Context(), row.OrganizationID.String(), row.ID.String())
			check(t, err)
			if tc.attempts == 1 &&
				(got.State != "starting" || got.RuntimeInstanceID != workers[0].id.String()) {
				t.Fatal("lost owner after ambiguous failure")
			}
		})
	}
}

func TestRestartFencesExpiredOwner(t *testing.T) {
	ctx := t.Context()
	db := testDatabase(t)
	q := sqlc.New(db)
	original := uuid.New()
	w := &worker{id: original}
	controller := NewController(db, q, placement.NewService([]*worker{w}), providers.NewService(nil, nil))
	row := pending(t, db, 0)
	_, err := controller.Start(ctx, row, 12000)
	check(t, err)
	read := func() sqlc.RuntimeSession {
		current, err := q.GetRuntimeSession(
			ctx,
			sqlc.GetRuntimeSessionParams{OrganizationID: row.OrganizationID, ID: row.ID},
		)
		check(t, err)
		return current
	}
	w.id = uuid.New()
	if _, err := controller.Start(ctx, read(), 12000); !errors.Is(err, placement.ErrOwnerUnavailable) {
		t.Fatalf("unexpected restart result: %v", err)
	}
	if w.starts.Load() != 1 {
		t.Fatal("replayed active session on replacement boot")
	}

	// Advance only this fixture's lease, without sleeping for a real timeout.
	_, err = db.Exec(ctx, `ALTER TABLE runtime_sessions DISABLE TRIGGER set_runtime_sessions_updated_at;
        UPDATE runtime_sessions SET updated_at=now()-interval '31 seconds';
        ALTER TABLE runtime_sessions ENABLE TRIGGER set_runtime_sessions_updated_at`)
	check(t, err)
	check(t, NewRecoveryJob(db, q).Run(ctx, sqlc.ListRuntimeRecoveryCandidatesParams{BatchSize: 100}))
	if got := read(); got.State != "failed" || got.Generation != 2 {
		t.Fatalf("got %s generation %d", got.State, got.Generation)
	}
	n, err := q.RenewRuntimeSession(
		ctx,
		sqlc.RenewRuntimeSessionParams{SessionID: row.ID, InstanceID: original, Generation: 1},
	)
	check(t, err)
	if n != 0 {
		t.Fatal("old boot renewed fenced session")
	}

	next := pending(t, db, 0)
	_, err = controller.Start(ctx, next, 12000)
	check(t, err)
	if w.starts.Load() != 2 {
		t.Fatal("new boot did not receive new call")
	}
}
