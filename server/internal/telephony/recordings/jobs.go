package recordings

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/observability"
	"github.com/kegryn/kegryn/server/internal/platform/storage"
)

func DefaultReconciliationJobConfig() ReconciliationJobConfig {
	return ReconciliationJobConfig{
		Interval:  30 * time.Second,
		Grace:     60 * time.Second,
		BatchSize: 200,
	}
}

func NewReconciliationJob(
	repo *Repository,
	config ReconciliationJobConfig,
) (*ReconciliationJob, error) {
	if repo == nil {
		return nil, fmt.Errorf("recording reconciliation repository is required")
	}
	if config.Interval <= 0 {
		config.Interval = 30 * time.Second
	}
	if config.Grace <= 0 {
		config.Grace = 60 * time.Second
	}
	if config.BatchSize <= 0 {
		config.BatchSize = 200
	}

	return &ReconciliationJob{
		repo:   repo,
		config: config,
		now:    time.Now,
	}, nil
}

func (j *ReconciliationJob) Run(ctx context.Context) error {
	if ctx == nil {
		return fmt.Errorf("recording reconciliation context is required")
	}

	j.runPass(ctx)

	ticker := time.NewTicker(j.config.Interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			j.runPass(ctx)
		}
	}
}

func (j *ReconciliationJob) runPass(ctx context.Context) {
	if err := j.Reconcile(ctx); err != nil && !errors.Is(err, context.Canceled) {
		log.Printf("recording reconciliation pass failed: %v", err)
	}
}

func (j *ReconciliationJob) Reconcile(ctx context.Context) (jobErr error) {
	ctx, end := observability.StartJob(ctx, "recording_reconcile")
	defer func() { end(jobErr) }()

	updatedBefore := j.now().UTC().Add(-j.config.Grace)
	stale, err := j.repo.ListForReconciliation(ctx, updatedBefore, j.config.BatchSize)
	if err != nil {
		return fmt.Errorf("list recordings for reconciliation: %w", err)
	}

	for _, recording := range stale {
		// A dead producer cannot finalize a partial WAV. Never upload it.
		var err error
		if recording.SourcePath != nil {
			_, err = os.Lstat(*recording.SourcePath)
		} else {
			err = os.ErrNotExist
		}
		if errors.Is(err, os.ErrNotExist) {
			_, err = j.repo.Fail(ctx, recording)
		} else if err == nil {
			err = j.repo.observe(ctx, recording, true, j.now().UTC())
		}
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("reconcile recording %s: %w", recording.ID, err)
		}
	}

	return nil
}

// DefaultStagingPath is the worker's private recording staging directory.
const DefaultStagingPath = "/var/lib/kegryn/recordings"

func DefaultIngestionConfig(stagingPath string) IngestionConfig {
	return IngestionConfig{
		Interval:    5 * time.Second,
		Lease:       2 * time.Minute,
		BaseRetry:   5 * time.Second,
		MaxRetry:    15 * time.Minute,
		MaxAttempts: 10,
		BatchSize:   50,
		StagingPath: stagingPath,
	}
}

func NewIngestionJob(
	repo *Repository,
	storage *storage.Service,
	config IngestionConfig,
) (*IngestionJob, error) {
	if repo == nil || storage == nil {
		return nil, fmt.Errorf("recording ingestion requires repository and storage")
	}
	defaults := DefaultIngestionConfig(config.StagingPath)
	if config.Interval <= 0 {
		config.Interval = defaults.Interval
	}
	if config.Lease <= 0 {
		config.Lease = defaults.Lease
	}
	if config.BaseRetry <= 0 {
		config.BaseRetry = defaults.BaseRetry
	}
	if config.MaxRetry <= 0 {
		config.MaxRetry = defaults.MaxRetry
	}
	if config.MaxAttempts <= 0 {
		config.MaxAttempts = defaults.MaxAttempts
	}
	if config.BatchSize <= 0 {
		config.BatchSize = defaults.BatchSize
	}
	config.StagingPath = filepath.Clean(strings.TrimSpace(config.StagingPath))
	if !filepath.IsAbs(config.StagingPath) {
		return nil, fmt.Errorf("recording staging path must be absolute")
	}
	return &IngestionJob{
		repo:    repo,
		storage: storage,
		config:  config,
		now:     time.Now,
	}, nil
}

func (j *IngestionJob) Run(ctx context.Context) error {
	j.runPass(ctx)
	ticker := time.NewTicker(j.config.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			j.runPass(ctx)
		}
	}
}

func (j *IngestionJob) runPass(ctx context.Context) {
	if err := j.Ingest(ctx); err != nil && !errors.Is(err, context.Canceled) {
		log.Printf("recording ingestion pass failed: %v", err)
	}
}

func (j *IngestionJob) Ingest(ctx context.Context) (jobErr error) {
	ctx, end := observability.StartJob(ctx, "recording_ingest")
	defer func() { end(jobErr) }()

	result := j.scan(ctx, j.now().UTC())
	// Claim just before each PUT. A slow object should not consume the leases
	// of every other file waiting behind it.
	for range j.config.BatchSize {
		now := j.now().UTC()
		items, err := j.repo.ListForUpload(ctx, now, now.Add(j.config.Lease), 1)
		if err != nil {
			return errors.Join(result, fmt.Errorf("claim recording upload: %w", err))
		}
		if len(items) == 0 {
			break
		}
		if err = j.ingestOne(ctx, items[0]); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			result = errors.Join(result, err)
		}
	}
	return result
}

func (j *IngestionJob) ingestOne(
	ctx context.Context,
	recording sqlc.Recording,
) error {
	path := filepath.Join(j.config.StagingPath, recording.ID.String()+".wav")
	if recording.SourcePath == nil || filepath.Base(*recording.SourcePath) != filepath.Base(path) ||
		recording.StorageKey == nil ||
		validateRecordingObjectKey(recording.OrganizationID, *recording.StorageKey) != nil {
		return j.retryOrFail(ctx, recording, errors.New("invalid recording destination"))
	}
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return j.retryOrFail(ctx, recording, err)
	}
	defer file.Close()
	size, err := validateWAV(file)
	if err != nil {
		return j.retryOrFail(ctx, recording, err)
	}
	client, err := j.storage.ForRecording(ctx, recording.OrganizationID, recording.StorageIntegrationID)
	if err != nil {
		return j.retryOrFail(ctx, recording, err)
	}
	upload, cancel := context.WithDeadline(ctx, recording.NextUploadAt.Time.Add(-time.Second))
	defer cancel()
	if err = client.PutRecording(upload, *recording.StorageKey, file, size); err != nil {
		return j.retryOrFail(ctx, recording, err)
	}
	if _, err = j.repo.CompleteUpload(ctx, recording, "wav", size); err != nil {
		return err
	}
	return removeStage(path)
}

func validateWAV(file *os.File) (int64, error) {
	info, err := file.Stat()
	if err != nil {
		return 0, err
	}
	var h [44]byte
	size := info.Size()
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || size <= 44 || (size-44)%640 != 0 {
		return 0, errors.New("invalid staged recording")
	}
	if _, err = io.ReadFull(file, h[:]); err != nil {
		return 0, err
	}
	le := binary.LittleEndian
	if string(h[:4]) != "RIFF" || int64(le.Uint32(h[4:])) != size-8 || string(h[8:16]) != "WAVEfmt " ||
		le.Uint32(
			h[16:],
		) != 16 || le.Uint16(h[20:]) != 1 || le.Uint16(h[22:]) != 2 || le.Uint32(h[24:]) != 8000 ||
		le.Uint32(h[28:]) != 32000 || le.Uint16(h[32:]) != 4 || le.Uint16(h[34:]) != 16 ||
		string(h[36:40]) != "data" || int64(le.Uint32(h[40:])) != size-44 {
		return 0, errors.New("invalid recording WAV header")
	}
	_, err = file.Seek(0, io.SeekStart)
	return size, err
}

func removeStage(path string) error {
	err := os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// Replay filesystem transitions after a worker restart. Only pre-authorized
// session IDs can advance, and only an atomically published WAV can upload.
func (j *IngestionJob) scan(ctx context.Context, now time.Time) error {
	entries, err := os.ReadDir(j.config.StagingPath)
	if err != nil {
		return err
	}
	var result error
	for _, entry := range entries {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !entry.Type().IsRegular() {
			continue
		}
		name := entry.Name()
		ext := filepath.Ext(name)
		if ext != ".part" && ext != ".wav" {
			continue
		}
		id, err := uuid.Parse(strings.TrimSuffix(name, ext))
		if err != nil || id.String()+ext != name {
			continue
		}
		path := filepath.Join(j.config.StagingPath, name)
		row, err := j.repo.queries.StagedRecording(ctx, sqlc.StagedRecordingParams{ID: id})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			err = removeStage(path)
		case err != nil:
		case row.Status == "completed" || row.Status == "failed" || row.Status == "deleted":
			err = removeStage(path)
		case row.Status == "reserved" || row.Status == "recording":
			err = j.repo.observe(ctx, row, ext == ".wav", now)
		}
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			result = errors.Join(result, err)
		}
	}
	return result
}

func (j *IngestionJob) retryOrFail(
	ctx context.Context,
	recording sqlc.Recording,
	cause error,
) error {
	if recording.UploadAttempts+1 >= j.config.MaxAttempts {
		if _, err := j.repo.Fail(ctx, recording); err != nil &&
			!errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("fail recording upload %s: %w", recording.ID, err)
		}
		return nil
	}
	delay := j.config.BaseRetry
	for attempt := int32(0); attempt < recording.UploadAttempts &&
		delay < j.config.MaxRetry; attempt++ {
		delay *= 2
	}
	if delay > j.config.MaxRetry {
		delay = j.config.MaxRetry
	}
	message := cause.Error()
	if len(message) > 1000 {
		message = message[:1000]
	}
	if err := j.repo.RetryUpload(
		ctx,
		recording,
		j.now().UTC().Add(delay),
		message,
	); err != nil {
		return fmt.Errorf("schedule recording upload retry %s: %w", recording.ID, err)
	}
	return nil
}
