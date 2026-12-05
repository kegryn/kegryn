package worker

import (
	"context"
	"fmt"
	"time"

	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	natsintegration "github.com/kegryn/kegryn/server/internal/integrations/nats"
	"github.com/kegryn/kegryn/server/internal/integrations/postgres"
	valkeyintegration "github.com/kegryn/kegryn/server/internal/integrations/valkey"
	"github.com/kegryn/kegryn/server/internal/observability/logging"
	"github.com/kegryn/kegryn/server/internal/platform/config"
	"github.com/kegryn/kegryn/server/internal/platform/idempotency"
	"github.com/kegryn/kegryn/server/internal/platform/outbox"
	"github.com/kegryn/kegryn/server/internal/platform/retention"
	"github.com/kegryn/kegryn/server/internal/integrations/rustfs"
	"github.com/kegryn/kegryn/server/internal/platform/webhooks"
	"github.com/kegryn/kegryn/server/internal/telephony/recordings"
	"github.com/kegryn/kegryn/server/internal/telephony/trunks"
)

type modules struct {
	postgres                    *postgres.Client
	valkey                       *valkeyintegration.Client
	nats                        *natsintegration.Client
	outbox                      *outbox.PublisherJob
	webhookConsumer             *webhooks.Consumer
	webhookDelivery             *webhooks.DeliveryJob
	recordingReconciliation     *recordings.ReconciliationJob
	recordingIngestion          *recordings.IngestionJob
	idempotencyCleanup          *idempotency.CleanupJob
	retentionCleanup            *retention.CleanupJob
	trunkHealth                 *trunks.HealthCheckJob
}

func newModules(ctx context.Context, cfg config.Config) (*modules, error) {
	postgresClient, err := postgres.New(ctx, postgres.DefaultConfig(cfg.DatabaseURL))
	if err != nil {
		return nil, fmt.Errorf("initialize PostgreSQL: %w", err)
	}

	valkeyClient, err := valkeyintegration.New(ctx, valkeyintegration.DefaultConfig(cfg.ValkeyAddress))
	if err != nil {
		postgresClient.Close()
		return nil, fmt.Errorf("initialize Valkey: %w", err)
	}

	natsClient, err := natsintegration.New(ctx, natsintegration.DefaultConfig(cfg.NATSURL))
	if err != nil {
		_ = valkeyClient.Close()
		postgresClient.Close()
		return nil, fmt.Errorf("initialize NATS: %w", err)
	}
	if err := natsClient.Provision(ctx, natsintegration.DefaultStreamLimits()); err != nil {
		_ = natsClient.Close()
		_ = valkeyClient.Close()
		postgresClient.Close()
		return nil, fmt.Errorf("provision NATS streams: %w", err)
	}

	closeDependencies := func() {
		_ = natsClient.Close()
		_ = valkeyClient.Close()
		postgresClient.Close()
	}
		queries := sqlc.New(postgresClient.Pool())

		recordingsRepository := recordings.NewRepository(postgresClient.Pool())
	recordingStorage, err := rustfs.New(rustfs.Config{
		Endpoint:  cfg.RustFSEndpoint,
		AccessKey: cfg.RustFSAccessKey,
		SecretKey: cfg.RustFSSecretKey,
		Bucket:    cfg.RustFSBucket,
	})
	if err != nil {
		closeDependencies()
		return nil, fmt.Errorf("initialize RustFS: %w", err)
	}
	if err := recordingStorage.EnsureBucket(ctx); err != nil {
		closeDependencies()
		return nil, fmt.Errorf("ensure RustFS recording bucket: %w", err)
	}
	recordingsService := recordings.NewService(recordingsRepository, recordingStorage)
	recordingIngestion, err := recordings.NewIngestionJob(
		recordingsRepository,
		recordingStorage,
		recordings.DefaultIngestionConfig(recordings.DefaultStagingPath),
	)
	if err != nil {
		closeDependencies()
		return nil, fmt.Errorf("initialize recording ingestion: %w", err)
	}
	recordingReconciliation, err := recordings.NewReconciliationJob(
		recordingsRepository,
		recordings.DefaultReconciliationJobConfig(),
	)
	if err != nil {
		closeDependencies()
		return nil, fmt.Errorf("initialize recording reconciliation: %w", err)
	}
	retentionCleanup, err := retention.NewCleanupJob(
		retention.NewRepository(queries),
		recordingsService,
		retention.DefaultCleanupJobConfig(),
	)
	if err != nil {
		closeDependencies()
		return nil, fmt.Errorf("initialize retention cleanup: %w", err)
	}

	idempotencyCleanup, err := idempotency.NewCleanupJob(
		idempotency.NewRepository(queries),
		time.Hour,
	)
	if err != nil {
		closeDependencies()
		return nil, fmt.Errorf("initialize idempotency cleanup: %w", err)
	}

	policy, err := cfg.SIPEgressPolicy()
	if err != nil {
		closeDependencies()
		return nil, err
	}
	trunkHealth, err := trunks.NewHealthCheckJob(
		trunks.NewRepository(queries),
		trunks.SIPOptionsProber{Policy: policy},
		trunks.DefaultHealthCheckConfig(),
	)
	if err != nil {
		closeDependencies()
		return nil, fmt.Errorf("initialize trunk health checks: %w", err)
	}

	outboxJob, err := outbox.NewPublisherJob(
		outbox.NewRepository(queries),
		outbox.NewPublisher(natsClient),
		outbox.DefaultPublisherJobConfig("worker-outbox"),
	)
	if err != nil {
		closeDependencies()
		return nil, fmt.Errorf("initialize outbox publisher: %w", err)
	}

	webhookRepository := webhooks.NewRepository(queries)
	webhookService := webhooks.NewService(webhookRepository, postgresClient.Pool())
	webhookDeliveryJob, err := webhooks.NewDeliveryJob(
		webhookRepository,
		webhooks.NewHTTPSender(),
		webhooks.DefaultDeliveryJobConfig("worker-webhooks"),
	)
	if err != nil {
		closeDependencies()
		return nil, fmt.Errorf("initialize webhook delivery worker: %w", err)
	}

	return &modules{
		postgres:                    postgresClient,
		valkey:                       valkeyClient,
		nats:                        natsClient,
		outbox:                      outboxJob,
		webhookConsumer:             webhooks.NewConsumer(natsClient, webhookService),
		webhookDelivery:             webhookDeliveryJob,
		recordingReconciliation:     recordingReconciliation,
		recordingIngestion:          recordingIngestion,
		idempotencyCleanup:          idempotencyCleanup,
		retentionCleanup:            retentionCleanup,
		trunkHealth:                 trunkHealth,
	}, nil
}

func (m *modules) close(logger *logging.Logger) {
	if m == nil {
		return
	}
	if m.opensips != nil {
		if err := m.opensips.Close(); err != nil {
			logger.Warn(context.Background(), "close OpenSIPS MI", "error", err)
		}
	}
	if m.nats != nil {
		if err := m.nats.Close(); err != nil {
			logger.Warn(context.Background(), "close NATS", "error", err)
		}
	}
	if m.valkey != nil {
		if err := m.valkey.Close(); err != nil {
			logger.Warn(context.Background(), "close Valkey", "error", err)
		}
	}
	if m.postgres != nil {
		m.postgres.Close()
	}
}
