package recordings

import (
	"time"

	"github.com/kegryn/kegryn/server/pkg/listquery"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/pgconv"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/platform/storage"
)

type Status string

const (
	StatusReserved  Status = "reserved"
	StatusRecording Status = "recording"
	StatusUploading Status = "uploading"
	StatusCompleted Status = "completed"
	StatusFailed    Status = "failed"
	StatusDeleted   Status = "deleted"
)

type EventType string

const (
	EventRecordingStopped   EventType = "recording.stopped"
	EventRecordingStarted   EventType = "recording.started"
	EventRecordingCompleted EventType = "recording.completed"
	EventRecordingFailed    EventType = "recording.failed"
	EventRecordingDeleted   EventType = "recording.deleted"
)

type Event struct {
	EventType      EventType         `json:"event_type"`
	OrganizationID uuid.UUID         `json:"organization_id"`
	RecordingID    uuid.UUID         `json:"recording_id"`
	CallID         uuid.UUID         `json:"call_id"`
	Resource       RecordingResponse `json:"resource"`
	OccurredAt     time.Time         `json:"occurred_at"`
}

type RecordingResponse struct {
	ID              uuid.UUID  `json:"id"`
	OrganizationID  uuid.UUID  `json:"organization_id"`
	CallID          uuid.UUID  `json:"call_id"`
	Status          string     `json:"status"`
	FileSizeBytes   *int64     `json:"file_size_bytes,omitempty"`
	Format          *string    `json:"format,omitempty"`
	DurationSeconds *int32     `json:"duration_seconds,omitempty"`
	StartedAt       *time.Time `json:"started_at,omitempty"`
	CompletedAt     *time.Time `json:"completed_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

type PlaybackResponse struct {
	URL string `json:"url"`
}

func recordingResponse(recording sqlc.Recording) RecordingResponse {
	return RecordingResponse{
		ID:              recording.ID,
		OrganizationID:  recording.OrganizationID,
		CallID:          recording.CallID,
		Status:          recording.Status,
		FileSizeBytes:   recording.FileSizeBytes,
		Format:          recording.Format,
		DurationSeconds: recording.DurationSeconds,
		StartedAt:       pgconv.TimestamptzToTimePtr(recording.StartedAt),
		CompletedAt:     pgconv.TimestamptzToTimePtr(recording.CompletedAt),
		CreatedAt:       pgconv.TimestamptzToTime(recording.CreatedAt),
		UpdatedAt:       pgconv.TimestamptzToTime(recording.UpdatedAt),
	}
}

type ListRequest struct {
	listquery.Page
	Status *string
	CallID *uuid.UUID
}

type ReconciliationJobConfig struct {
	Interval  time.Duration
	Grace     time.Duration
	BatchSize int32
}

type ReconciliationJob struct {
	repo   *Repository
	config ReconciliationJobConfig
	now    func() time.Time
}

type IngestionConfig struct {
	Interval    time.Duration
	Lease       time.Duration
	BaseRetry   time.Duration
	MaxRetry    time.Duration
	MaxAttempts int32
	BatchSize   int32
	StagingPath string
}

type IngestionJob struct {
	repo    *Repository
	storage *storage.Service
	config  IngestionConfig
	now     func() time.Time
}

type DeletionResult struct {
	Message string `json:"message"`
}
