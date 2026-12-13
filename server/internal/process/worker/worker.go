package worker

import (
	"context"
	"fmt"

	"github.com/kegryn/kegryn/server/internal/observability"
	"github.com/kegryn/kegryn/server/internal/observability/metrics"
	"github.com/kegryn/kegryn/server/internal/platform/config"
)

func Run(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}

	if err := cfg.ValidateForWorker(); err != nil {
		return fmt.Errorf("validate configuration: %w", err)
	}

	obs, err := observability.Start(ctx, cfg.Observability, "worker", cfg.AppEnv)
	if err != nil {
		return fmt.Errorf("initialize observability: %w", err)
	}
	defer obs.Shutdown()
	logger := obs.Logger

	modules, err := newModules(ctx, cfg)
	if err != nil {
		return err
	}
	defer modules.close(logger)
	ctx = metrics.WithRegistry(ctx, modules.metrics)
	modules.postgres.RegisterMetrics(modules.metrics.Registry)

	if err := modules.ready(ctx); err != nil {
		return fmt.Errorf("worker readiness: %w", err)
	}

	if err := runWorkloadsWithReadiness(ctx, logger, modules); err != nil {
		return fmt.Errorf("worker runtime: %w", err)
	}

	logger.Info(context.Background(), "worker stopped")
	return nil
}
