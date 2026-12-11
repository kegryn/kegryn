package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/integrations/s3"
	"github.com/kegryn/kegryn/server/internal/security/encryption"
	"github.com/kegryn/kegryn/server/pkg/apperror"
)

type Service struct {
	repo   *Repository
	cipher *encryption.Cipher
}

func NewService(repo *Repository, cipher *encryption.Cipher) *Service {
	return &Service{repo: repo, cipher: cipher}
}

func (s *Service) Create(ctx context.Context, org uuid.UUID, req CreateRequest) (Integration, error) {
	name, err := normalizeName(req.Name)
	if err != nil {
		return Integration{}, err
	}
	region := strings.TrimSpace(req.Region)
	if region == "" {
		region = "us-east-1"
	}
	credentials := req.Credentials
	row := sqlc.StorageIntegration{
		ID:             uuid.New(),
		OrganizationID: org,
		Name:           name,
		EndpointUrl:    strings.TrimSpace(req.EndpointURL),
		Region:         region,
		Bucket:         strings.TrimSpace(req.Bucket),
		ObjectPrefix:   strings.TrimSpace(req.ObjectPrefix),
		UsePathStyle:   req.UsePathStyle,
	}
	if _, err := clientFor(row, credentials); err != nil {
		return Integration{}, apperror.NewBadRequest(err.Error())
	}
	sealed, err := s.cipher.EncryptForScope(credentialScope(row), credentials.SecretAccessKey)
	if err != nil {
		return Integration{}, apperror.NewInternal("encrypt S3 credentials", err)
	}
	saved, err := s.repo.queries.CreateStorageIntegration(ctx, sqlc.CreateStorageIntegrationParams{
		ID:                        row.ID,
		OrganizationID:            org,
		Name:                      row.Name,
		EndpointUrl:               row.EndpointUrl,
		Region:                    row.Region,
		Bucket:                    row.Bucket,
		ObjectPrefix:              row.ObjectPrefix,
		UsePathStyle:              row.UsePathStyle,
		AccessKeyID:               credentials.AccessKeyID,
		SecretAccessKeyCiphertext: sealed,
	})
	if err != nil {
		return Integration{}, apperror.NewInternal("create storage integration", err)
	}
	return fromRow(saved), nil
}

func (s *Service) List(ctx context.Context, org uuid.UUID) ([]sqlc.ListStorageIntegrationsRow, error) {
	rows, err := s.repo.queries.ListStorageIntegrations(ctx, sqlc.ListStorageIntegrationsParams{
		OrganizationID: org,
	})
	if err != nil {
		return nil, apperror.NewInternal("list storage integrations", err)
	}
	return rows, nil
}

func (s *Service) Get(ctx context.Context, org, id uuid.UUID) (Integration, error) {
	row, err := s.get(ctx, org, id)
	if err != nil {
		return Integration{}, err
	}
	return fromRow(row), nil
}

func (s *Service) Update(ctx context.Context, org, id uuid.UUID, input UpdateRequest) (Integration, error) {
	if input.Name == nil && input.Status == nil && input.AccessKeyID == nil && input.SecretAccessKey == nil {
		return Integration{}, apperror.NewBadRequest("provide a name, credentials, or active status")
	}
	if input.Status != nil && *input.Status != "active" {
		return Integration{}, apperror.NewBadRequest("status must be active")
	}
	rotate := input.AccessKeyID != nil && input.SecretAccessKey != nil
	if (input.AccessKeyID != nil || input.SecretAccessKey != nil) && !rotate {
		return Integration{}, apperror.NewBadRequest("access_key_id and secret_access_key must be supplied together")
	}
	row, err := s.get(ctx, org, id)
	if err != nil {
		return Integration{}, err
	}
	params := sqlc.UpdateStorageIntegrationParams{
		OrganizationID:    org,
		ID:                id,
		ExpectedUpdatedAt: row.UpdatedAt,
		MakeActive:        input.Status != nil,
	}
	if input.Name != nil {
		name, err := normalizeName(*input.Name)
		if err != nil {
			return Integration{}, err
		}
		params.Name = &name
	}
	if rotate {
		credentials := Credentials{AccessKeyID: *input.AccessKeyID, SecretAccessKey: *input.SecretAccessKey}
		client, err := clientFor(row, credentials)
		if err != nil {
			return Integration{}, apperror.NewBadRequest(err.Error())
		}
		if err := verifyBucket(ctx, client, org); err != nil {
			return Integration{}, apperror.NewServiceUnavailable("could not verify replacement S3 credentials", err)
		}
		sealed, err := s.cipher.EncryptForScope(credentialScope(row), credentials.SecretAccessKey)
		if err != nil {
			return Integration{}, apperror.NewInternal("encrypt S3 credentials", err)
		}
		params.AccessKeyID = input.AccessKeyID
		params.SecretAccessKeyCiphertext = &sealed
	} else if params.MakeActive {
		if err := s.verify(ctx, row); err != nil {
			return Integration{}, err
		}
	}
	updated, err := s.repo.update(ctx, params)
	if err != nil {
		return Integration{}, changeError(err, "update storage integration")
	}
	return fromRow(updated), nil
}

func (s *Service) Delete(ctx context.Context, org, id uuid.UUID) error {
	_, err := s.repo.queries.DeleteStorageIntegration(ctx, sqlc.DeleteStorageIntegrationParams{
		OrganizationID: org,
		ID:             id,
	})
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return apperror.NewNotFound("storage integration not found")
	case errors.As(err, &pgErr) && pgErr.Code == "23503":
		return apperror.NewConflict("recordings still reference this storage integration")
	default:
		return changeError(err, "delete storage integration")
	}
}

func (s *Service) Test(ctx context.Context, org, id uuid.UUID) error {
	row, err := s.get(ctx, org, id)
	if err != nil {
		return err
	}
	return s.verify(ctx, row)
}

func (s *Service) verify(ctx context.Context, row sqlc.StorageIntegration) error {
	client, err := s.client(row)
	if err != nil {
		return err
	}
	if err := verifyBucket(ctx, client, row.OrganizationID); err != nil {
		return apperror.NewServiceUnavailable("could not verify S3 bucket access", err)
	}
	return nil
}

func normalizeName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n == 0 || n > 128 {
		return "", apperror.NewBadRequest("name must contain 1 to 128 characters")
	}
	return name, nil
}

func (s *Service) ForRecording(ctx context.Context, org uuid.UUID, integrationID *uuid.UUID) (*s3.Client, error) {
	if integrationID == nil {
		return nil, fmt.Errorf("recording has no storage destination")
	}
	row, err := s.get(ctx, org, *integrationID)
	if err != nil {
		return nil, err
	}
	if row.Status != "active" && row.Status != "retired" {
		return nil, fmt.Errorf("recording storage destination is unavailable")
	}
	return s.client(row)
}

func (s *Service) get(ctx context.Context, org, id uuid.UUID) (sqlc.StorageIntegration, error) {
	row, err := s.repo.queries.GetStorageIntegration(ctx, sqlc.GetStorageIntegrationParams{
		OrganizationID: org,
		ID:             id,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return sqlc.StorageIntegration{}, apperror.NewNotFound("storage integration not found")
	}
	if err != nil {
		return sqlc.StorageIntegration{}, apperror.NewInternal("get storage integration", err)
	}
	return row, nil
}

func (s *Service) client(row sqlc.StorageIntegration) (*s3.Client, error) {
	secret, err := s.cipher.DecryptForScope(credentialScope(row), row.SecretAccessKeyCiphertext)
	if err != nil {
		return nil, apperror.NewInternal("decrypt S3 credentials", err)
	}
	return clientFor(row, Credentials{AccessKeyID: row.AccessKeyID, SecretAccessKey: secret})
}

func credentialScope(row sqlc.StorageIntegration) string {
	return "storage:" + row.OrganizationID.String() + ":" + row.ID.String()
}

func clientFor(row sqlc.StorageIntegration, credentials Credentials) (*s3.Client, error) {
	return s3.New(s3.Config{
		Endpoint:     row.EndpointUrl,
		Region:       row.Region,
		Bucket:       row.Bucket,
		ObjectPrefix: row.ObjectPrefix,
		UsePathStyle: row.UsePathStyle,
		AccessKey:    credentials.AccessKeyID,
		SecretKey:    credentials.SecretAccessKey,
	})
}

func verifyBucket(ctx context.Context, client *s3.Client, org uuid.UUID) (result error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	key := "organizations/" + org.String() + "/recordings/verification/" + uuid.NewString()
	const payload = "kegryn storage verification"
	if err := client.PutObject(ctx, key, "application/octet-stream", strings.NewReader(payload), int64(len(payload))); err != nil {
		return err
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		result = errors.Join(result, client.DeleteObject(cleanup, key))
	}()
	object, err := client.GetObject(ctx, key)
	if err != nil {
		return err
	}
	defer object.Body.Close()
	content, err := io.ReadAll(io.LimitReader(object.Body, int64(len(payload)+1)))
	if err != nil {
		return err
	}
	if string(content) != payload {
		return fmt.Errorf("S3 verification object did not match")
	}
	return nil
}

func changeError(err error, operation string) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.NewConflict("storage configuration changed during the request")
	}
	if err != nil {
		return apperror.NewInternal(operation, err)
	}
	return nil
}
