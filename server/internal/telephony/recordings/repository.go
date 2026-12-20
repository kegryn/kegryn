package recordings

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/database/pgconv"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/platform/outbox"
)

type Repository struct {
	db      *pgxpool.Pool
	queries *sqlc.Queries
	outbox  *outbox.Repository
}

func NewRepository(db *pgxpool.Pool) *Repository {
	if db == nil {
		panic("recordings: database is required")
	}

	queries := sqlc.New(db)
	return &Repository{
		db:      db,
		queries: queries,
		outbox:  outbox.NewRepository(queries),
	}
}

func (r *Repository) WithTx(tx pgx.Tx) *Repository {
	queries := r.queries.WithTx(tx)
	return &Repository{
		db:      r.db,
		queries: queries,
		outbox:  outbox.NewRepository(queries),
	}
}

func (r *Repository) Get(
	ctx context.Context,
	organizationID uuid.UUID,
	id uuid.UUID,
) (sqlc.Recording, error) {
	return r.queries.GetRecording(ctx, sqlc.GetRecordingParams{
		OrganizationID: organizationID,
		ID:             id,
	})
}

func (r *Repository) GetIncludingDeleted(
	ctx context.Context,
	organizationID uuid.UUID,
	id uuid.UUID,
) (sqlc.Recording, error) {
	return r.queries.GetRecordingIncludingDeleted(ctx, sqlc.GetRecordingIncludingDeletedParams{
		OrganizationID: organizationID,
		ID:             id,
	})
}

func (r *Repository) MarkReadyForUpload(
	ctx context.Context,
	recording sqlc.Recording,
	stoppedAt time.Time,
) (sqlc.Recording, error) {
	return r.mutate(ctx, EventRecordingStopped, func(repo *Repository) (sqlc.Recording, error) {
		return repo.queries.MarkRecordingReadyForUpload(ctx, sqlc.MarkRecordingReadyForUploadParams{
			StoppedAt:      pgtype.Timestamptz{Time: stoppedAt.UTC(), Valid: true},
			OrganizationID: recording.OrganizationID,
			ID:             recording.ID,
		})
	})
}

func (r *Repository) ListForUpload(
	ctx context.Context,
	claimedAt, leaseUntil time.Time,
	batchSize int32,
) ([]sqlc.Recording, error) {
	return r.queries.ListRecordingsForUpload(ctx, sqlc.ListRecordingsForUploadParams{
		ClaimedAt:        pgtype.Timestamptz{Time: claimedAt.UTC(), Valid: true},
		BatchSize:        batchSize,
		UploadLeaseUntil: pgtype.Timestamptz{Time: leaseUntil.UTC(), Valid: true},
	})
}

func (r *Repository) RetryUpload(
	ctx context.Context,
	recording sqlc.Recording,
	next time.Time,
	message string,
) error {
	_, err := r.queries.RetryRecordingUpload(ctx, sqlc.RetryRecordingUploadParams{
		Lease:        recording.NextUploadAt,
		UploadError:  &message,
		NextUploadAt: pgtype.Timestamptz{Time: next.UTC(), Valid: true},
		ID:           recording.ID,
	})
	return err
}

func (r *Repository) List(
	ctx context.Context,
	organizationID uuid.UUID,
	req ListRequest,
) ([]sqlc.Recording, error) {
	return r.queries.ListRecordings(ctx, sqlc.ListRecordingsParams{
		SortKey: req.SortKey,

		OrganizationID: organizationID,
		PageOffset:     req.Offset,
		PageLimit:      req.Limit + 1,
		Status:         req.Status,
		CallID:         req.CallID,
		CreatedFrom:    pgconv.NullableTimestamptz(req.From),
		CreatedBefore:  pgconv.NullableTimestamptz(req.To),
	})
}

func (r *Repository) ListForReconciliation(
	ctx context.Context,
	updatedBefore time.Time,
	batchSize int32,
) ([]sqlc.Recording, error) {
	return r.queries.ListRecordingsForReconciliation(ctx, sqlc.ListRecordingsForReconciliationParams{
		UpdatedBefore: pgtype.Timestamptz{
			Time:  updatedBefore,
			Valid: true,
		},
		BatchSize: batchSize,
	})
}

func (r *Repository) Start(ctx context.Context, id uuid.UUID, at time.Time) (sqlc.Recording, error) {
	return r.mutate(ctx, EventRecordingStarted, func(repo *Repository) (sqlc.Recording, error) {
		return repo.queries.StartRecording(
			ctx,
			sqlc.StartRecordingParams{ID: id, StartedAt: pgtype.Timestamptz{Time: at, Valid: true}},
		)
	})
}

func (r *Repository) CompleteUpload(
	ctx context.Context,
	recording sqlc.Recording,
	format string,
	size int64,
) (sqlc.Recording, error) {
	duration := int32((size - 44) / 32000) // 8 kHz stereo PCM16
	return r.mutate(
		ctx,
		EventRecordingCompleted,
		func(repo *Repository) (sqlc.Recording, error) {
			return repo.queries.CompleteRecording(ctx, sqlc.CompleteRecordingParams{
				Lease:           recording.NextUploadAt,
				DurationSeconds: &duration,
				FileSizeBytes:   &size,
				Format:          &format,
				OrganizationID:  recording.OrganizationID,
				ID:              recording.ID,
			})
		},
	)
}

func (r *Repository) Fail(
	ctx context.Context,
	recording sqlc.Recording,
) (sqlc.Recording, error) {
	return r.mutate(
		ctx,
		EventRecordingFailed,
		func(repo *Repository) (sqlc.Recording, error) {
			return repo.queries.FailRecording(ctx, sqlc.FailRecordingParams{
				Lease:          recording.NextUploadAt,
				OrganizationID: recording.OrganizationID,
				ID:             recording.ID,
			})
		},
	)
}

func (r *Repository) Delete(
	ctx context.Context,
	recording sqlc.Recording,
) (sqlc.Recording, error) {
	return r.mutate(
		ctx,
		EventRecordingDeleted,
		func(repo *Repository) (sqlc.Recording, error) {
			return repo.queries.DeleteRecording(ctx, sqlc.DeleteRecordingParams{
				OrganizationID: recording.OrganizationID,
				ID:             recording.ID,
			})
		},
	)
}

type recordingMutation func(*Repository) (sqlc.Recording, error)

func (r *Repository) mutate(
	ctx context.Context,
	eventType EventType,
	mutation recordingMutation,
) (sqlc.Recording, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return sqlc.Recording{}, fmt.Errorf("begin recording transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	repo := r.WithTx(tx)
	recording, err := mutation(repo)
	if err != nil {
		return sqlc.Recording{}, err
	}

	occurredAt := time.Now().UTC()
	if _, err := repo.outbox.Insert(ctx, outbox.Event{
		Subject:       string(eventType),
		AggregateType: "recording",
		AggregateID:   recording.ID,
		Payload: Event{
			EventType:      eventType,
			OrganizationID: recording.OrganizationID,
			RecordingID:    recording.ID,
			CallID:         recording.CallID,
			Resource:       recordingResponse(recording),
			OccurredAt:     occurredAt,
		},
		Headers: map[string]string{
			"event_type":      string(eventType),
			"organization_id": recording.OrganizationID.String(),
			"schema_version":  "1",
		},
	}); err != nil {
		return sqlc.Recording{}, fmt.Errorf("insert recording outbox event: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return sqlc.Recording{}, fmt.Errorf("commit recording transaction: %w", err)
	}

	return recording, nil
}

// Reserve pins the destination before media can flow. A rejected assignment
// may be retried on another worker with the same session ID.
func Reserve(
	ctx context.Context,
	q *sqlc.Queries,
	policy *entitlements.Service,
	org, session uuid.UUID,
) error {
	destination, err := q.RecordingDestination(ctx, sqlc.RecordingDestinationParams{OrganizationID: org})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if err = policy.CheckStorage(ctx, org, destination.KmsKeyID); err != nil {
		return err
	}
	path := filepath.Join(DefaultStagingPath, session.String()+".wav")
	prefix, err := recordingStoragePrefix(org)
	if err != nil {
		return err
	}
	key := prefix + time.Now().UTC().Format("2006/01/02") + "/" + session.String() + ".wav"
	return q.ReserveRecording(ctx, sqlc.ReserveRecordingParams{
		ID:                   session,
		OrganizationID:       org,
		SourcePath:           &path,
		StorageKey:           &key,
		StorageIntegrationID: &destination.ID,
	})
}

func (r *Repository) observe(ctx context.Context, row sqlc.Recording, ready bool, now time.Time) error {
	if row.Status == string(StatusReserved) {
		var err error
		row, err = r.Start(ctx, row.ID, row.CreatedAt.Time)
		if err != nil {
			return err
		}
	}
	if ready && row.Status == string(StatusRecording) {
		_, err := r.MarkReadyForUpload(ctx, row, now)
		return err
	}
	return nil
}
