package worker

import (
	"context"
	"errors"
	"fmt"

	"github.com/kegryn/kegryn/server/internal/observability/logging"
	"github.com/kegryn/kegryn/server/internal/observability/metrics"
	"golang.org/x/sync/errgroup"
)

func runWorkloads(ctx context.Context, logger *logging.Logger, modules *modules) error {
	group, groupCtx := errgroup.WithContext(ctx)

	run := func(name string, job func(context.Context) error) {
		group.Go(func() error {
			finish := metrics.StartOperation(groupCtx, "workload", name)
			logger.Info(groupCtx, name+" started")
			if err := job(groupCtx); err != nil {
				if groupCtx.Err() != nil && errors.Is(err, groupCtx.Err()) {
					finish("stopped")
				} else {
					finish("error")
				}
				return fmt.Errorf("%s: %w", name, err)
			}
			finish("stopped")
			return nil
		})
	}

	run("email delivery worker", modules.emailDelivery.Run)
	run("outbox publisher", modules.outbox.Run)
	if modules.knowledgeConsumer != nil {
		run("knowledge indexing", modules.knowledgeConsumer.Run)
	}
	run("knowledge cleanup", func(ctx context.Context) error {
		return modules.knowledgeCleanup.Run(ctx, func(err error) {
			logger.Warn(ctx, "knowledge cleanup will retry", "error", err)
		})
	})
	run("tool invocation recovery", func(ctx context.Context) error {
		return modules.toolRecovery.Run(ctx, func(err error) {
			logger.Warn(ctx, "tool invocation recovery will retry", "error", err)
		})
	})
	run("webhook consumer", modules.webhookConsumer.Run)
	run("webhook delivery worker", modules.webhookDelivery.Run)
	run("recording reconciliation", modules.recordingReconciliation.Run)
	run("recording ingestion", modules.recordingIngestion.Run)
	run("idempotency cleanup", modules.idempotencyCleanup.Run)
	run("retention cleanup", modules.retentionCleanup.Run)
	run("trunk endpoint health checks", modules.trunkHealth.Run)

	return group.Wait()
}
