package recordings

import (
	"context"
	"errors"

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
	return &Service{
		repo:    repo,
		storage: storage,
	}
}

func (s *Service) Get(ctx context.Context, organizationID, id uuid.UUID) (sqlc.Recording, error) {
	if err := validateOrganizationID(organizationID); err != nil {
		return sqlc.Recording{}, err
	}
	recording, err := s.repo.Get(ctx, organizationID, id)
	return recording, readError(err)
}

func (s *Service) List(
	ctx context.Context,
	organizationID uuid.UUID,
	req ListRequest,
) ([]sqlc.Recording, error) {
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

func (s *Service) playbackObject(
	ctx context.Context,
	organizationID, id uuid.UUID,
) (*s3.Client, string, error) {
	recording, err := s.Get(ctx, organizationID, id)
	if err != nil {
		return nil, "", err
	}
	if recording.Status != string(StatusCompleted) {
		return nil, "", apperror.NewConflict("recording is not available for playback")
	}
	if err := s.validateDestination(recording); err != nil {
		return nil, "", err
	}
	client, err := s.storage.ForRecording(ctx, recording.OrganizationID, recording.StorageIntegrationID)
	return client, *recording.StorageKey, err
}

func (s *Service) validateDestination(recording sqlc.Recording) error {
	if s.storage == nil || recording.StorageIntegrationID == nil {
		return apperror.NewServiceUnavailable("recording storage is unavailable", nil)
	}
	if recording.StorageKey == nil ||
		validateRecordingObjectKey(recording.OrganizationID, *recording.StorageKey) != nil {
		return apperror.NewServiceUnavailable("recording storage key is invalid", nil)
	}
	return nil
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
	if recording.Status == string(StatusReserved) || recording.Status == string(StatusRecording) ||
		recording.Status == string(StatusUploading) {
		return apperror.NewConflict("recording cannot be deleted before upload completes")
	}
	// A failed conditional PUT may refer to an object we never wrote.
	if recording.Status == string(StatusCompleted) {
		if err := s.validateDestination(recording); err != nil {
			return err
		}
		if err := s.storage.DeleteRecordingObject(
			ctx,
			organizationID,
			recording.StorageIntegrationID,
			*recording.StorageKey,
		); err != nil {
			return apperror.NewServiceUnavailable("delete recording object", err)
		}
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
