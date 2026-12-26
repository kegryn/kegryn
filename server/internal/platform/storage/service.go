package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/database/pgconv"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/integrations/s3"
	"github.com/kegryn/kegryn/server/internal/platform/email"
	"github.com/kegryn/kegryn/server/internal/security/encryption"
	"github.com/kegryn/kegryn/server/pkg/apperror"
)

type Service struct {
	emails *email.Service
	policy *entitlements.Service
	repo   *Repository
	cipher *encryption.Cipher
}

func NewService(
	repo *Repository,
	cipher *encryption.Cipher,
	policy *entitlements.Service,
	emails *email.Service,
) *Service {
	return &Service{
		emails: emails,
		repo:   repo,
		cipher: cipher,
		policy: policy,
	}
}

func (s *Service) Create(ctx context.Context, org uuid.UUID, req CreateStorage) (Integration, error) {
	if err := s.policy.CheckStorage(ctx, org); err != nil {
		return Integration{}, err
	}
	name, err := normalizeName(req.Name)
	if err != nil {
		return Integration{}, err
	}
	credentials := req.Credentials
	row := sqlc.StorageIntegration{
		ID:             uuid.New(),
		OrganizationID: org,
		Name:           name,
		EndpointUrl:    strings.TrimSpace(req.EndpointURL),
		Bucket:         strings.TrimSpace(req.Bucket),
	}
	client, err := clientFor(row, credentials)
	if err != nil {
		return Integration{}, apperror.NewBadRequest(err.Error())
	}
	if err := verifyBucket(ctx, client, org); err != nil {
		return Integration{}, apperror.NewServiceUnavailable("could not verify S3 bucket access", err)
	}
	sealed, err := s.cipher.EncryptForScope(credentialScope(row), credentials.SecretAccessKey)
	if err != nil {
		return Integration{}, apperror.NewInternal("encrypt S3 credentials", err)
	}
	saved, err := s.repo.create(ctx, sqlc.CreateStorageIntegrationParams{
		ID:                        row.ID,
		OrganizationID:            org,
		Name:                      row.Name,
		EndpointUrl:               row.EndpointUrl,
		Bucket:                    row.Bucket,
		AccessKeyID:               credentials.AccessKeyID,
		SecretAccessKeyCiphertext: sealed,
	})
	if err != nil {
		return Integration{}, apperror.NewInternal("create storage integration", err)
	}
	return fromRow(saved), nil
}

func (s *Service) List(ctx context.Context, org uuid.UUID) ([]Integration, error) {
	rows, err := s.repo.queries.ListStorageIntegrations(ctx, sqlc.ListStorageIntegrationsParams{
		OrganizationID: org,
	})
	if err != nil {
		return nil, apperror.NewInternal("list storage integrations", err)
	}
	items := make([]Integration, 0, len(rows))
	for _, row := range rows {
		items = append(items, Integration{
			ID:          row.ID,
			Name:        row.Name,
			EndpointURL: row.EndpointUrl,
			Bucket:      row.Bucket,
			RecordCalls: row.RecordCalls,
			Status:      row.Status,
			CreatedAt:   row.CreatedAt.Time,
			UpdatedAt:   row.UpdatedAt.Time,
		})
	}
	return items, nil
}

func (s *Service) Get(ctx context.Context, org, id uuid.UUID) (Integration, error) {
	row, err := s.get(ctx, org, id)
	if err != nil {
		return Integration{}, err
	}
	return fromRow(row), nil
}

func (s *Service) RotateCredentials(ctx context.Context, org, id uuid.UUID, credentials Credentials) error {
	row, err := s.get(ctx, org, id)
	if err != nil {
		return err
	}
	if err := s.policy.CheckStorage(ctx, org); err != nil {
		return err
	}
	client, err := clientFor(row, credentials)
	if err != nil {
		return apperror.NewBadRequest(err.Error())
	}
	if err := verifyBucket(ctx, client, org); err != nil {
		return apperror.NewServiceUnavailable("could not verify replacement S3 credentials", err)
	}
	sealed, err := s.cipher.EncryptForScope(credentialScope(row), credentials.SecretAccessKey)
	if err != nil {
		return apperror.NewInternal("encrypt S3 credentials", err)
	}
	_, err = s.repo.queries.RotateStorageIntegrationCredentials(
		ctx,
		sqlc.RotateStorageIntegrationCredentialsParams{
			OrganizationID:            org,
			ID:                        id,
			ExpectedUpdatedAt:         row.UpdatedAt,
			AccessKeyID:               credentials.AccessKeyID,
			SecretAccessKeyCiphertext: sealed,
		},
	)
	return changeError(err, "rotate storage integration credentials")
}

func (s *Service) Test(ctx context.Context, org, id uuid.UUID) error {
	row, err := s.get(ctx, org, id)
	if err != nil {
		return err
	}
	if err := s.policy.CheckStorage(ctx, org); err != nil {
		return err
	}
	client, err := s.client(row)
	if err != nil {
		return err
	}
	err = verifyBucket(ctx, client, row.OrganizationID)
	if row.Status == "active" && ctx.Err() == nil {
		if alertErr := s.updateStorageAlert(ctx, row, err != nil); alertErr != nil {
			slog.ErrorContext(ctx, "storage email update failed", "integration_id", row.ID)
		}
	}
	if err != nil {
		return apperror.NewServiceUnavailable("could not verify S3 bucket access", err)
	}
	return nil
}

// Serialize concurrent checks and discard results from superseded credentials.
func (s *Service) updateStorageAlert(ctx context.Context, row sqlc.StorageIntegration, failed bool) error {
	return pgx.BeginFunc(ctx, s.repo.db, func(tx pgx.Tx) error {
		q := s.repo.queries.WithTx(tx)
		_, err := q.LockActiveStorageIntegration(ctx, sqlc.LockActiveStorageIntegrationParams{
			OrganizationID:    row.OrganizationID,
			ID:                row.ID,
			ExpectedUpdatedAt: row.UpdatedAt,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		key := "storage:" + row.ID.String()
		if !failed {
			return s.emails.CancelTx(ctx, tx, key)
		}

		now := time.Now().UTC()
		since := now.Add(-time.Hour)
		recent, err := q.HasRecentEmailDelivery(ctx, sqlc.HasRecentEmailDeliveryParams{
			CancellationKey: &key,
			Template:        email.TemplateStorageUnavailable,
			Since:           pgconv.NullableTimestamptz(&since),
		})
		if err != nil || recent {
			return err
		}
		return s.emails.QueueOrganizationTx(ctx, tx, row.OrganizationID, email.Request{
			Subject:         "Kegryn storage integration unavailable",
			Template:        email.TemplateStorageUnavailable,
			CancellationKey: &key,
			Data: email.Data{
				Storage:    strings.Join(strings.Fields(row.Name), " "),
				StorageURL: s.emails.ConsoleURL(),
				DetectedAt: &now,
				ExpiresAt:  now.Add(time.Hour),
			},
		})
	})
}

func normalizeName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n == 0 || n > 128 {
		return "", apperror.NewBadRequest("name must contain 1 to 128 characters")
	}
	return name, nil
}

func (s *Service) ForRecording(
	ctx context.Context,
	org uuid.UUID,
	integrationID *uuid.UUID,
) (*s3.Client, error) {
	return s.recordingClient(ctx, org, integrationID, false)
}

// Cleanup must remain available after a downgrade. Never return the unrestricted client.
func (s *Service) DeleteRecordingObject(
	ctx context.Context,
	org uuid.UUID,
	integrationID *uuid.UUID,
	key string,
) error {
	c, err := s.recordingClient(ctx, org, integrationID, true)
	if err != nil {
		return err
	}
	return c.DeleteObject(ctx, key)
}

func (s *Service) recordingClient(
	ctx context.Context,
	org uuid.UUID,
	integrationID *uuid.UUID,
	cleanup bool,
) (*s3.Client, error) {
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
	if !cleanup {
		if err := s.policy.CheckStorage(ctx, org); err != nil {
			return nil, err
		}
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
	return clientFor(row, Credentials{
		AccessKeyID:     row.AccessKeyID,
		SecretAccessKey: secret,
	})
}

func credentialScope(row sqlc.StorageIntegration) string {
	return "storage:" + row.OrganizationID.String() + ":" + row.ID.String()
}

func clientFor(row sqlc.StorageIntegration, credentials Credentials) (*s3.Client, error) {
	return s3.New(s3.Config{
		Endpoint:  row.EndpointUrl,
		Bucket:    row.Bucket,
		AccessKey: credentials.AccessKeyID,
		SecretKey: credentials.SecretAccessKey,
	})
}

func verifyBucket(ctx context.Context, client *s3.Client, org uuid.UUID) (result error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	key := "organizations/" + org.String() + "/recordings/verification/" + uuid.NewString()
	const payload = "kegryn storage verification"
	if err := client.PutObject(
		ctx,
		key,
		"application/octet-stream",
		strings.NewReader(payload),
		int64(len(payload)),
	); err != nil {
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

func (s *Service) SetRecordingPolicy(ctx context.Context, org, id uuid.UUID, enabled bool) error {
	params := sqlc.SetRecordingPolicyParams{ID: id, OrganizationID: org, RecordCalls: enabled}
	if enabled {
		row, err := s.get(ctx, org, id)
		if err != nil {
			return err
		}
		if row.Status != "active" {
			return apperror.NewConflict("only active storage integrations can enable recording")
		}
		if err := s.policy.CheckStorage(ctx, org); err != nil {
			return err
		}
		client, err := s.client(row)
		if err != nil {
			return err
		}
		if err := verifyBucket(ctx, client, org); err != nil {
			return apperror.NewServiceUnavailable("could not verify S3 bucket access", err)
		}
		params.ExpectedUpdatedAt = row.UpdatedAt
	}
	_, err := s.repo.queries.SetRecordingPolicy(ctx, params)
	return changeError(err, "set call recording policy")
}

// ForKnowledgeUpload resolves the current verified BYOS destination independently of recording.
func (s *Service) ForKnowledgeUpload(ctx context.Context, org uuid.UUID) (uuid.UUID, *s3.Client, error) {
	if err := s.policy.CheckStorage(ctx, org); err != nil {
		return uuid.Nil, nil, err
	}
	row, err := s.repo.queries.GetActiveStorageIntegration(ctx, sqlc.GetActiveStorageIntegrationParams{
		OrganizationID: org,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, nil, apperror.NewConflict("an active storage integration is required")
	}
	if err != nil {
		return uuid.Nil, nil, apperror.NewInternal("resolve knowledge storage", err)
	}
	client, err := s.client(row)
	return row.ID, client, err
}

// KnowledgeObject reads a revision from the exact BYOS integration that accepted the upload.
func (s *Service) KnowledgeObject(
	ctx context.Context,
	org, integrationID uuid.UUID,
	key string,
) (*s3.Object, error) {
	client, err := s.knowledgeClient(ctx, org, integrationID, key)
	if err != nil {
		return nil, err
	}
	return client.GetObject(ctx, key)
}

func (s *Service) DeleteKnowledgeObject(ctx context.Context, org, integrationID uuid.UUID, key string) error {
	client, err := s.knowledgeClient(ctx, org, integrationID, key)
	if err != nil {
		return err
	}
	return client.DeleteObject(ctx, key)
}

func (s *Service) knowledgeClient(
	ctx context.Context, org, integrationID uuid.UUID, key string,
) (*s3.Client, error) {
	if !strings.HasPrefix(key, "kegryn/knowledge/") {
		return nil, fmt.Errorf("invalid knowledge object key")
	}
	row, err := s.get(ctx, org, integrationID)
	if err != nil {
		return nil, err
	}
	if row.Status != "active" && row.Status != "retired" {
		return nil, fmt.Errorf("knowledge storage destination is unavailable")
	}
	return s.client(row)
}
