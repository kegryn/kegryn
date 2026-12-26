package worker

import (
	"context"
	"fmt"
	"time"

	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/governance/retention"
	natsintegration "github.com/kegryn/kegryn/server/internal/integrations/nats"
	"github.com/kegryn/kegryn/server/internal/integrations/postgres"
	"github.com/kegryn/kegryn/server/internal/integrations/reloop"
	valkeyintegration "github.com/kegryn/kegryn/server/internal/integrations/valkey"
	"github.com/kegryn/kegryn/server/internal/observability/logging"
	"github.com/kegryn/kegryn/server/internal/observability/metrics"
	"github.com/kegryn/kegryn/server/internal/platform/config"
	"github.com/kegryn/kegryn/server/internal/platform/email"
	"github.com/kegryn/kegryn/server/internal/platform/idempotency"
	"github.com/kegryn/kegryn/server/internal/platform/knowledge"
	"github.com/kegryn/kegryn/server/internal/platform/outbox"
	"github.com/kegryn/kegryn/server/internal/platform/storage"
	"github.com/kegryn/kegryn/server/internal/platform/webhooks"
	"github.com/kegryn/kegryn/server/internal/runtime/tools"
	"github.com/kegryn/kegryn/server/internal/security/encryption"
	"github.com/kegryn/kegryn/server/internal/telephony/recordings"
	"github.com/kegryn/kegryn/server/internal/telephony/trunks"
)

type modules struct {
	toolRecovery            *tools.RecoveryJob
	knowledgeCleanup        *knowledge.CleanupJob
	knowledgeIndex          *knowledge.Index
	knowledgeConsumer       *knowledge.Consumer
	metrics                 *metrics.Registry
	emailDelivery           *email.DeliveryJob
	postgres                *postgres.Client
	valkey                  *valkeyintegration.Client
	nats                    *natsintegration.Client
	outbox                  *outbox.PublisherJob
	webhookConsumer         *webhooks.Consumer
	webhookDelivery         *webhooks.DeliveryJob
	recordingReconciliation *recordings.ReconciliationJob
	recordingIngestion      *recordings.IngestionJob
	idempotencyCleanup      *idempotency.CleanupJob
	retentionCleanup        *retention.CleanupJob
	trunkHealth             *trunks.HealthCheckJob
}

func newModules(ctx context.Context, cfg config.Config) (*modules, error) {
	if !email.ValidURL(cfg.FrontendURL) {
		return nil, fmt.Errorf("invalid FRONTEND_URL for transactional email")
	}
	client, err := reloop.NewClient(cfg.ReloopKey, cfg.ReloopFrom)
	if err != nil {
		return nil, fmt.Errorf("initialize Reloop: %w", err)
	}

	postgresClient, err := postgres.New(ctx, postgres.DefaultConfig(cfg.DatabaseURL))
	if err != nil {
		return nil, fmt.Errorf("initialize PostgreSQL: %w", err)
	}

	valkeyConfig := valkeyintegration.DefaultConfig()
	valkeyConfig.Address = cfg.ValkeyAddress
	valkeyClient, err := valkeyintegration.NewClient(valkeyConfig)
	if err != nil {
		postgresClient.Close()
		return nil, fmt.Errorf("initialize Valkey: %w", err)
	}

	natsClient, err := natsintegration.New(ctx, natsintegration.DefaultConfig(cfg.NATSURL))
	if err != nil {
		valkeyClient.Close()
		postgresClient.Close()
		return nil, fmt.Errorf("initialize NATS: %w", err)
	}
	if err := natsClient.Provision(ctx, natsintegration.DefaultStreamLimits()); err != nil {
		_ = natsClient.Close()
		valkeyClient.Close()
		postgresClient.Close()
		return nil, fmt.Errorf("provision NATS streams: %w", err)
	}

	closeDependencies := func() {
		_ = natsClient.Close()
		valkeyClient.Close()
		postgresClient.Close()
	}
	queries := sqlc.New(postgresClient.Pool())
	recordingsRepository := recordings.NewRepository(postgresClient.Pool())
	cipher, err := encryption.New(cfg.EncryptionKey)
	if err != nil {
		closeDependencies()
		return nil, fmt.Errorf("initialize storage credential cipher: %w", err)
	}
	billingPolicy := entitlements.NewService(postgresClient.Pool())
	mailQueue := email.NewService(cipher, cfg.FrontendURL)
	recordingStorage := storage.NewService(
		storage.NewRepository(postgresClient.Pool()),
		cipher,
		billingPolicy,
		mailQueue,
	)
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
	webhookService := webhooks.NewService(
		webhookRepository,
		postgresClient.Pool(),
		mailQueue,
	)
	webhookDeliveryJob, err := webhooks.NewDeliveryJob(
		webhookService,
		webhooks.NewHTTPSender(),
		webhooks.DefaultDeliveryJobConfig("worker-webhooks"),
	)
	if err != nil {
		closeDependencies()
		return nil, fmt.Errorf("initialize webhook delivery worker: %w", err)
	}

	index, err := knowledge.OpenIndex(cfg.QdrantAddress, cfg.KnowledgeEmbeddingsAddress)
	if err != nil {
		closeDependencies()
		return nil, fmt.Errorf("initialize knowledge indexing: %w", err)
	}
	var knowledgeConsumer *knowledge.Consumer
	if index != nil {
		job := knowledge.NewIndexJob(knowledge.NewRepository(queries), recordingStorage, index)
		knowledgeConsumer = knowledge.NewConsumer(natsClient, job)
	}

	cleanup, err := knowledge.NewCleanupJob(
		knowledge.NewRepository(queries),
		recordingStorage,
		cfg.QdrantAddress,
	)
	if err != nil {
		if index != nil {
			_ = index.Close()
		}
		closeDependencies()
		return nil, fmt.Errorf("initialize knowledge cleanup: %w", err)
	}
	return &modules{
		toolRecovery: tools.NewRecoveryJob(queries), knowledgeCleanup: cleanup,
		knowledgeIndex:    index,
		knowledgeConsumer: knowledgeConsumer,
		metrics:           metrics.New(),
		emailDelivery: email.NewDeliveryJob(
			email.NewRepository(postgresClient.Pool()),
			cipher,
			client,
		),
		postgres:                postgresClient,
		valkey:                  valkeyClient,
		nats:                    natsClient,
		outbox:                  outboxJob,
		webhookConsumer:         webhooks.NewConsumer(natsClient, webhookService),
		webhookDelivery:         webhookDeliveryJob,
		recordingReconciliation: recordingReconciliation,
		recordingIngestion:      recordingIngestion,
		idempotencyCleanup:      idempotencyCleanup,
		retentionCleanup:        retentionCleanup,
		trunkHealth:             trunkHealth,
	}, nil
}

func (m *modules) close(logger *logging.Logger) {
	if m == nil {
		return
	}
	if m.knowledgeCleanup != nil {
		if err := m.knowledgeCleanup.Close(); err != nil {
			logger.Warn(context.Background(), "close knowledge cleanup", "error", err)
		}
	}
	if m.knowledgeIndex != nil {
		if err := m.knowledgeIndex.Close(); err != nil {
			logger.Warn(context.Background(), "close knowledge index", "error", err)
		}
	}
	if m.nats != nil {
		if err := m.nats.Close(); err != nil {
			logger.Warn(context.Background(), "close NATS", "error", err)
		}
	}
	if m.valkey != nil {
		m.valkey.Close()
	}
	if m.postgres != nil {
		m.postgres.Close()
	}
}
