package s3_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/database/testdb"
	"github.com/kegryn/kegryn/server/internal/governance/retention"
	"github.com/kegryn/kegryn/server/internal/integrations/s3"
	"github.com/kegryn/kegryn/server/internal/platform/storage"
	"github.com/kegryn/kegryn/server/internal/security/encryption"
	"github.com/kegryn/kegryn/server/internal/telephony/recordings"
)

type bucket struct {
	audio []byte
	puts  int
}

func (b *bucket) RoundTrip(r *http.Request) (*http.Response, error) {
	if !strings.HasPrefix(r.URL.Path, "/original/organizations/") || !strings.HasSuffix(r.URL.Path, ".wav") {
		return nil, errors.New("wrong recording destination")
	}
	res := &http.Response{Request: r, StatusCode: 200, Body: http.NoBody, Header: make(http.Header)}
	switch r.Method {
	case http.MethodPut:
		if r.Header.Get("If-None-Match") != "*" {
			return nil, errors.New("unconditional upload")
		}
		b.puts++
		if b.audio == nil {
			data, err := io.ReadAll(r.Body)
			if err != nil {
				return nil, err
			}
			b.audio = data
			// Persist the audio but return a non-retryable SDK error to exercise worker recovery.
			res.StatusCode = 400
		} else {
			res.StatusCode = 412
			res.Body = io.NopCloser(strings.NewReader("<Error><Code>PreconditionFailed</Code></Error>"))
		}
	case http.MethodGet:
		res.Body = io.NopCloser(bytes.NewReader(b.audio))
		res.Header.Set("Content-Length", strconv.Itoa(len(b.audio)))
		res.Header.Set("Content-Type", "audio/wav")
	case http.MethodDelete:
		b.audio = nil
	default:
		return nil, errors.New("unexpected request")
	}
	return res, nil
}

func TestRecordingDelivery(t *testing.T) {
	dsn, python := os.Getenv("BYOS_TEST_DATABASE_URL"), os.Getenv("KEGRYN_RUNTIME_TEST_PYTHON")
	if dsn == "" || python == "" {
		t.Skip("requires BYOS_TEST_DATABASE_URL and KEGRYN_RUNTIME_TEST_PYTHON")
	}
	ctx := t.Context()
	db := testdb.Open(t, dsn, "../../../migrations")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	run := func(query string, args ...any) { t.Helper(); _, err := db.Exec(ctx, query, args...); must(err) }
	org, id, store := uuid.New(), uuid.New(), uuid.New()
	run("INSERT INTO organizations(id,name,email) VALUES($1,'test','byos@example.org')", org)
	run("INSERT INTO billing_accounts(organization_id) VALUES($1)", org)
	run("INSERT INTO billing_contracts VALUES($1,now()-interval '1 day',now()+interval '1 day',250,5,30,500,1000)", org)
	run("INSERT INTO agents(id,organization_id,name,instructions) VALUES($1,$2,'fixture','test')", id, org)
	run("INSERT INTO calls(id,organization_id,direction,state,from_uri,to_uri) VALUES($1,$2,'inbound','active','a','b')", id, org)
	run("INSERT INTO runtime_instances(id,identity,endpoint) VALUES($1,'test','local')", id)
	run("INSERT INTO runtime_sessions(id,organization_id,agent_id,call_id,state,runtime_instance_id,instructions,model_configuration) VALUES($1,$2,$1,$1,'starting',$1,'test','{}')", id, org)
	cipher, err := encryption.New(base64.RawURLEncoding.EncodeToString(make([]byte, 32)))
	must(err)
	secret, err := cipher.EncryptForScope("storage:"+org.String()+":"+store.String(), "secret")
	must(err)
	run("INSERT INTO storage_integrations(id,organization_id,name,endpoint_url,bucket,use_path_style,access_key_id,secret_access_key_ciphertext,status) VALUES($1,$2,'test','https://s3.example.com','original',true,'test',$3,'active')", store, org, secret)
	policy := entitlements.NewService(db)
	service := storage.NewService(storage.NewRepository(db), cipher, policy, nil)
	repo := recordings.NewRepository(db)
	q := sqlc.New(db)
	must(recordings.Reserve(ctx, q, policy, org, id))
	if _, err = repo.Get(ctx, org, id); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("recording was not opt-in")
	}
	must(service.SetRecordingPolicy(ctx, org, store, true))
	must(recordings.Reserve(ctx, q, policy, org, id))
	// A worker refusal may be reassigned only after removing its unused reservation.
	_, err = q.ReleaseRejectedAdmission(ctx, sqlc.ReleaseRejectedAdmissionParams{OrganizationID: org, ID: id, Generation: 1, RuntimeInstanceID: &id})
	must(err)
	if _, err = repo.Get(ctx, org, id); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("rejected assignment retained capture")
	}
	run("UPDATE runtime_sessions SET state='starting',runtime_instance_id=$1 WHERE id=$1", id)
	must(recordings.Reserve(ctx, q, policy, org, id))
	// Replacement integrations cannot redirect previously admitted calls.
	run("UPDATE storage_integrations SET status='retired' WHERE id=$1", store)
	run("INSERT INTO storage_integrations(organization_id,name,endpoint_url,bucket,access_key_id,secret_access_key_ciphertext,status) VALUES($1,'other','https://s3.example.com','replacement','test','other','active')", org)
	dir := t.TempDir()
	cmd := exec.CommandContext(ctx, python, "-c", `import asyncio,os,sys
from pathlib import Path
from runtime.tests.test_recording import capture
asyncio.run(capture(Path(sys.argv[1]),sys.argv[2],int(os.getenv("RTPENGINE_TEST_PORT") or 0)))`, dir, id.String())
	cmd.Dir = "../../../.."
	if data, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("capture: %s %v", data, err)
	}
	path := filepath.Join(dir, id.String()+".wav")
	original, err := os.ReadFile(path)
	must(err)
	target := &bucket{}
	s3.UseTestTransport(t, target)
	job, err := recordings.NewIngestionJob(repo, service, recordings.DefaultIngestionConfig(dir))
	must(err)
	must(job.Ingest(ctx))
	row, err := repo.Get(ctx, org, id)
	must(err)
	if row.Status != "uploading" || row.UploadAttempts != 1 || !bytes.Equal(target.audio, original) {
		t.Fatalf("lost ack status=%s attempts=%d puts=%d error=%v", row.Status, row.UploadAttempts, target.puts, row.UploadError)
	}
	run("UPDATE recordings SET next_upload_at=now() WHERE id=$1", id)
	// A dead worker loses its lease. A stale completion must not publish an event.
	claimed, err := repo.ListForUpload(ctx, time.Now(), time.Now().Add(time.Minute), 1)
	must(err)
	if len(claimed) != 1 {
		t.Fatal("missing upload claim")
	}
	again, err := repo.ListForUpload(ctx, time.Now(), time.Now().Add(time.Minute), 1)
	must(err)
	if len(again) != 0 {
		t.Fatal("duplicate upload lease")
	}
	run("UPDATE recordings SET next_upload_at=now() WHERE id=$1", id)
	if _, err = repo.CompleteUpload(ctx, claimed[0], "wav", int64(len(original))); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("accepted stale completion")
	}
	must(job.Ingest(ctx))
	must(job.Ingest(ctx))
	if _, err = os.Stat(path); !os.IsNotExist(err) || target.puts != 2 {
		t.Fatal("staging cleanup or duplicate upload failed")
	}
	playback := recordings.NewService(repo, service)
	object, err := playback.OpenPlayback(ctx, org, id)
	must(err)
	data, err := io.ReadAll(object.Body)
	must(err)
	must(object.Body.Close())
	if !bytes.Equal(data, original) {
		t.Fatal("wrong audio")
	}
	run("UPDATE recordings SET created_at=now()-interval '2 days' WHERE id=$1", id)
	run("INSERT INTO retention_policies(organization_id,resource,retention_days) VALUES($1,'recordings',1)", org)
	cleanup, err := retention.NewCleanupJob(retention.NewRepository(q), playback, retention.DefaultCleanupJobConfig())
	must(err)
	deadline, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
	defer cancel()
	must(cleanup.Run(deadline))
	if target.audio != nil {
		t.Fatal("retention left remote audio")
	}
	// Simulate a crash before the producer can publish the WAV.
	partial := uuid.New()
	run("INSERT INTO recordings(id,organization_id,call_id,status,source_path) VALUES($1,$2,$3,'recording',$4)", partial, org, id, filepath.Join(dir, partial.String()+".wav"))
	part := filepath.Join(dir, partial.String()+".part")
	must(os.WriteFile(part, original[:44], 0600))
	run("UPDATE runtime_sessions SET state='completed',ended_at=now()-interval '2 minutes' WHERE id=$1", id)
	run("UPDATE calls SET state='completed',ended_at=now() WHERE id=$1", id)
	reconciliation, err := recordings.NewReconciliationJob(repo, recordings.ReconciliationJobConfig{Grace: time.Microsecond})
	must(err)
	must(reconciliation.Reconcile(ctx))
	must(job.Ingest(ctx))
	failed, err := repo.Get(ctx, org, partial)
	must(err)
	if _, err = os.Stat(part); failed.Status != "failed" || !os.IsNotExist(err) || target.puts != 2 {
		t.Fatal("partial capture escaped cleanup")
	}
	var events []string
	must(db.QueryRow(ctx, "SELECT array_agg(subject ORDER BY created_at) FROM outbox_events WHERE aggregate_id=$1 AND aggregate_type='recording'", id).Scan(&events))
	if strings.Join(events, ",") != "recording.started,recording.stopped,recording.completed,recording.deleted" {
		t.Fatal(events)
	}
}
