package worker

import (
	"context"
	"fmt"

	"golang.org/x/sync/errgroup"

	"github.com/kegryn/kegryn/server/internal/observability/logging"
)

func runWorkloads(ctx context.Context, logger *logging.Logger, modules *modules) error {
	group, groupCtx := errgroup.WithContext(ctx)

	run := func(name string, job func(context.Context) error) {
		group.Go(func() error {
			logger.Info(groupCtx, name+" started")
			if err := job(groupCtx); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			return nil
		})
	}

	if modules.emailDelivery != nil {
		run("email delivery worker", modules.emailDelivery.Run)
	} else {
		logger.Warn(ctx, "email delivery disabled because RELOOP_KEY is unset")
	}
	run("outbox publisher", modules.outbox.Run)
	run("webhook consumer", modules.webhookConsumer.Run)
	run("webhook delivery worker", modules.webhookDelivery.Run)
	run("recording reconciliation", modules.recordingReconciliation.Run)
	run("recording ingestion", modules.recordingIngestion.Run)
	run("idempotency cleanup", modules.idempotencyCleanup.Run)
	run("retention cleanup", modules.retentionCleanup.Run)
	run("trunk endpoint health checks", modules.trunkHealth.Run)

	return group.Wait()
}
