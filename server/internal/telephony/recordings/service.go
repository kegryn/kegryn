package recordings

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/integrations/s3"
	"github.com/kegryn/kegryn/server/internal/platform/storage"
	"github.com/kegryn/kegryn/server/pkg/apperror"
)

type Service struct {
	repo    *Repository
	storage *storage.Service
}

func NewService(repo *Repository, storage *storage.Service) *Service {
	if repo == nil {
		panic("recordings: repository is required")
	}
	return &Service{repo: repo, storage: storage}
}

func (s *Service) Get(ctx context.Context, organizationID, id uuid.UUID) (sqlc.Recording, error) {
	if err := validateOrganizationID(organizationID); err != nil {
		return sqlc.Recording{}, err
	}
	recording, err := s.repo.Get(ctx, organizationID, id)
	return recording, readError(err)
}

func (s *Service) List(ctx context.Context, organizationID uuid.UUID, req ListRequest) ([]sqlc.Recording, error) {
	if err := validateFilters(req); err != nil {
		return nil, err
	}

	if err := validateOrganizationID(organizationID); err != nil {
		return nil, err
	}
	if err := validatePagination(req.Offset, req.Limit); err != nil {
		return nil, err
	}
	recordings, err := s.repo.List(ctx, organizationID, req)
	if err != nil {
		return nil, apperror.NewInternal("list recordings", err)
	}
	return recordings, nil
}

func (s *Service) ObserveStarted(ctx context.Context, event LifecycleEvent) error {
	_, err := s.getOrStart(ctx, event)
	return err
}

func (s *Service) ObserveStopped(ctx context.Context, event LifecycleEvent) error {
	recording, err := s.getOrStart(ctx, event)
	if err != nil || recording.ID == uuid.Nil || recording.Status != string(StatusRecording) {
		return err
	}

	_, err = s.repo.MarkReadyForUpload(ctx, recording, eventTimestamp(event))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return apperror.NewInternal("complete recording lifecycle", err)
	}
	return nil
}

func (s *Service) getOrStart(ctx context.Context, event LifecycleEvent) (sqlc.Recording, error) {
	path := strings.TrimSpace(event.Path)
	if event.CallID == uuid.Nil || path == "" {
		return sqlc.Recording{}, apperror.NewBadRequest("recording lifecycle event requires call id and path")
	}

	recording, err := s.repo.GetBySourcePath(ctx, event.CallID, path)
	if err == nil {
		return recording, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return sqlc.Recording{}, apperror.NewInternal("get recording by media path", err)
	}

	org, err := s.repo.GetCallOrganizationID(ctx, event.CallID)
	if errors.Is(err, pgx.ErrNoRows) {
		return sqlc.Recording{}, nil
	}
	if err != nil {
		return sqlc.Recording{}, apperror.NewInternal("resolve recording call", err)
	}

	recording, err = s.repo.Start(ctx, org, event.CallID, path, eventTimestamp(event))
	if errors.Is(err, pgx.ErrNoRows) {
		// A concurrent event created the same recording.
		recording, err = s.repo.GetBySourcePath(ctx, event.CallID, path)
	}
	if err != nil {
		return sqlc.Recording{}, apperror.NewInternal("start recording lifecycle", err)
	}
	return recording, nil
}

func eventTimestamp(event LifecycleEvent) time.Time {
	if event.OccurredAt.IsZero() {
		return time.Now().UTC()
	}
	return event.OccurredAt.UTC()
}

func (s *Service) Playback(ctx context.Context, organizationID, id uuid.UUID) (PlaybackResponse, error) {
	if _, _, err := s.playbackObject(ctx, organizationID, id); err != nil {
		return PlaybackResponse{}, err
	}
	return PlaybackResponse{URL: "/v1/recordings/" + id.String() + "/playback/content"}, nil
}

func (s *Service) OpenPlayback(ctx context.Context, organizationID, id uuid.UUID) (*s3.Object, error) {
	client, key, err := s.playbackObject(ctx, organizationID, id)
	if err != nil {
		return nil, err
	}
	object, err := client.GetObject(ctx, key)
	if err != nil {
		return nil, apperror.NewServiceUnavailable("open recording object", err)
	}
	return object, nil
}

func (s *Service) playbackObject(ctx context.Context, organizationID, id uuid.UUID) (*s3.Client, string, error) {
	recording, err := s.Get(ctx, organizationID, id)
	if err != nil {
		return nil, "", err
	}
	if recording.Status != string(StatusCompleted) {
		return nil, "", apperror.NewConflict("recording is not available for playback")
	}
	return s.recordingObject(ctx, recording)
}

func (s *Service) recordingObject(ctx context.Context, recording sqlc.Recording) (*s3.Client, string, error) {
	if s.storage == nil || recording.StorageIntegrationID == nil {
		return nil, "", apperror.NewServiceUnavailable("recording storage is unavailable", nil)
	}
	if recording.StorageKey == nil || validateRecordingObjectKey(recording.OrganizationID, *recording.StorageKey) != nil {
		return nil, "", apperror.NewServiceUnavailable("recording storage key is invalid", nil)
	}
	client, err := s.storage.ForRecording(ctx, recording.OrganizationID, recording.StorageIntegrationID)
	if err != nil {
		return nil, "", apperror.NewServiceUnavailable("recording storage is unavailable", err)
	}
	return client, *recording.StorageKey, nil
}

func (s *Service) Delete(ctx context.Context, organizationID, id uuid.UUID) error {
	if err := validateOrganizationID(organizationID); err != nil {
		return err
	}

	recording, err := s.repo.GetIncludingDeleted(ctx, organizationID, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.NewNotFound("recording not found")
	}
	if err != nil {
		return apperror.NewInternal("get recording", err)
	}
	if recording.Status == string(StatusDeleted) {
		return nil
	}
	if recording.Status == string(StatusRecording) || recording.Status == string(StatusUploading) {
		return apperror.NewConflict("recording cannot be deleted before upload completes")
	}
	client, key, err := s.recordingObject(ctx, recording)
	if err != nil {
		return err
	}
	if err := client.DeleteObject(ctx, key); err != nil {
		return apperror.NewServiceUnavailable("delete recording object", err)
	}

	_, err = s.repo.Delete(ctx, recording)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return apperror.NewInternal("delete recording", err)
	}
	return nil
}

func readError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.NewNotFound("recording not found")
	}
	if err != nil {
		return apperror.NewInternal("get recording", err)
	}
	return nil
}
