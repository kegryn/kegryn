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
	path := strings.TrimSpace(event.Path)
	if event.CallID == uuid.Nil || path == "" {
		return apperror.NewBadRequest("recording lifecycle event requires call id and path")
	}
	if event.OccurredAt.IsZero() {
		event.OccurredAt = time.Now().UTC()
	}

	organizationID, err := s.repo.GetCallOrganizationID(ctx, event.CallID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return apperror.NewInternal("resolve recording call", err)
	}

	_, err = s.repo.GetByCallStorageKey(ctx, event.CallID, path)
	if err == nil {
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return apperror.NewInternal("get recording by media path", err)
	}

	_, err = s.repo.Start(ctx, organizationID, event.CallID, path, event.OccurredAt.UTC())
	if err != nil {
		if _, readErr := s.repo.GetByCallStorageKey(ctx, event.CallID, path); readErr == nil {
			return nil
		}
		return apperror.NewInternal("start recording lifecycle", err)
	}
	return nil
}

func (s *Service) ObserveStopped(ctx context.Context, event LifecycleEvent) error {
	path := strings.TrimSpace(event.Path)
	if event.CallID == uuid.Nil || path == "" {
		return apperror.NewBadRequest("recording lifecycle event requires call id and path")
	}

	recording, err := s.repo.GetByCallStorageKey(ctx, event.CallID, path)
	if errors.Is(err, pgx.ErrNoRows) {
		if startErr := s.ObserveStarted(ctx, event); startErr != nil {
			return startErr
		}
		recording, err = s.repo.GetByCallStorageKey(ctx, event.CallID, path)
	}
	if err != nil {
		return apperror.NewInternal("get recording by media path", err)
	}
	if recording.Status == string(StatusUploading) || recording.Status == string(StatusCompleted) || recording.Status == string(StatusFailed) || recording.Status == string(StatusDeleted) {
		return nil
	}

	stoppedAt := event.OccurredAt
	if stoppedAt.IsZero() {
		stoppedAt = time.Now().UTC()
	}
	_, err = s.repo.MarkReadyForUpload(ctx, recording, stoppedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return apperror.NewInternal("complete recording lifecycle", err)
	}
	return nil
}

func (s *Service) Playback(ctx context.Context, organizationID, id uuid.UUID) (PlaybackResponse, error) {
	recording, err := s.Get(ctx, organizationID, id)
	if err != nil {
		return PlaybackResponse{}, err
	}
	if recording.Status != string(StatusCompleted) {
		return PlaybackResponse{}, apperror.NewConflict("recording is not available for playback")
	}
	if s.storage == nil || recording.StorageIntegrationID == nil {
		return PlaybackResponse{}, apperror.NewServiceUnavailable("recording storage is unavailable", nil)
	}
	if recording.StorageKey == nil || validateRecordingObjectKey(recording.OrganizationID, *recording.StorageKey) != nil {
		return PlaybackResponse{}, apperror.NewServiceUnavailable("recording storage key is invalid", nil)
	}
	if _, err := s.storage.ForRecording(ctx, recording.OrganizationID, recording.StorageIntegrationID); err != nil {
		return PlaybackResponse{}, apperror.NewServiceUnavailable("recording storage is unavailable", err)
	}
	return PlaybackResponse{URL: "/v1/recordings/" + recording.ID.String() + "/playback/content"}, nil
}

func (s *Service) OpenPlayback(
	ctx context.Context,
	organizationID, id uuid.UUID,
) (*s3.Object, error) {
	recording, err := s.Get(ctx, organizationID, id)
	if err != nil {
		return nil, err
	}
	if recording.Status != string(StatusCompleted) {
		return nil, apperror.NewConflict("recording is not available for playback")
	}
	if s.storage == nil || recording.StorageIntegrationID == nil {
		return nil, apperror.NewServiceUnavailable("recording storage is unavailable", nil)
	}
	if recording.StorageKey == nil || validateRecordingObjectKey(recording.OrganizationID, *recording.StorageKey) != nil {
		return nil, apperror.NewServiceUnavailable("recording storage key is invalid", nil)
	}
	client, err := s.storage.ForRecording(ctx, recording.OrganizationID, recording.StorageIntegrationID)
	if err != nil {
		return nil, apperror.NewServiceUnavailable("recording storage is unavailable", err)
	}
	object, err := client.GetObject(ctx, *recording.StorageKey)
	if err != nil {
		return nil, apperror.NewServiceUnavailable("open recording object", err)
	}
	return object, nil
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
	if s.storage == nil || recording.StorageIntegrationID == nil {
		return apperror.NewServiceUnavailable("recording storage is unavailable", nil)
	}
	if recording.StorageKey == nil || validateRecordingObjectKey(recording.OrganizationID, *recording.StorageKey) != nil {
		return apperror.NewServiceUnavailable("recording storage key is invalid", nil)
	}
	client, err := s.storage.ForRecording(ctx, recording.OrganizationID, recording.StorageIntegrationID)
	if err != nil {
		return apperror.NewServiceUnavailable("recording storage is unavailable", err)
	}
	if err := client.DeleteObject(ctx, *recording.StorageKey); err != nil {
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
