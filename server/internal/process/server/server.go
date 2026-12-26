package server

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"sync"
	"time"

	runtimeintegration "github.com/kegryn/kegryn/server/internal/integrations/runtime"
	"github.com/kegryn/kegryn/server/internal/observability"
	"github.com/kegryn/kegryn/server/internal/observability/metrics"
	"github.com/kegryn/kegryn/server/internal/platform/config"
	"github.com/kegryn/kegryn/server/internal/platform/knowledge"
	"github.com/kegryn/kegryn/server/internal/runtime/sessions"
	"github.com/kegryn/kegryn/server/internal/runtime/transport"
)

func Run(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}

	if err := cfg.ValidateForServer(); err != nil {
		return fmt.Errorf("validate configuration: %w", err)
	}

	obs, err := observability.Start(ctx, cfg.Observability, "server", cfg.AppEnv)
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
	if err := modules.startOpenSIPSEvents(ctx, logger); err != nil {
		return fmt.Errorf("start OpenSIPS call events: %w", err)
	}

	httpServer := &http.Server{
		Addr:              ":8080",
		Handler:           newRouter(cfg, logger, modules),
		ReadHeaderTimeout: 10 * time.Second,
	}

	controlErr := make(chan error, 2)
	if len(modules.workers) > 0 {
		runtimeToken := os.Getenv("RUNTIME_TOKEN")
		controlToken, mediaToken := os.Getenv("SERVER_TOKEN"), os.Getenv("MEDIA_TOKEN")
		if runtimeToken == controlToken || runtimeToken == mediaToken {
			return errors.New("runtime service credentials must be distinct")
		}
		index, err := knowledge.OpenIndex(cfg.QdrantAddress, cfg.KnowledgeEmbeddingsAddress)
		if err != nil {
			return fmt.Errorf("initialize knowledge search: %w", err)
		}
		if index != nil {
			defer func() {
				if err := index.Close(); err != nil {
					logger.Warn(context.Background(), "close knowledge index", "error", err)
				}
			}()
		}
		control, err := transport.New(
			ctx,
			controlToken,
			mediaToken,
			modules.postgres.Pool(),
			modules.metrics,
			modules.billing,
			index,
		)
		if err != nil {
			return fmt.Errorf("initialize control plane: %w", err)
		}
		transport.RegisterMedia(control, modules.postgres.Pool(), modules.queries, modules.runtime.Sessions)
		defer func() {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			transport.Shutdown(shutdownCtx, control)
		}()
		// Bind only the two private interfaces. Never expose gRPC on API or egress networks.
		for _, address := range []string{runtimeintegration.ControlAddress, runtimeintegration.MediaAddress} {
			listener, err := net.Listen("tcp", address)
			if err != nil {
				return fmt.Errorf("listen control plane: %w", err)
			}
			go func() { controlErr <- control.Serve(listener) }()
		}
	}

	jobsCtx, stopJobs := context.WithCancel(ctx)
	var jobs sync.WaitGroup
	defer func() {
		stopJobs()
		jobs.Wait()
	}()

	// Reconcile expired holds even if the server restarts without workers.
	jobs.Go(func() {
		job := sessions.NewRecoveryJob(modules.postgres.Pool(), modules.queries)
		job.Serve(jobsCtx, func(err error) {
			logger.Warn(ctx, "runtime recovery failed", "error", err)
		})
	})
	if len(modules.workers) > 0 {
		jobs.Go(func() { modules.runtime.Placement.Run(jobsCtx) })
	}
	jobs.Go(func() {
		modules.telephony.Calls.Service.EnforceTraffic(jobsCtx, func(err error) {
			logger.Warn(ctx, "traffic enforcement failed", "error", err)
		})
	})
	jobs.Go(func() {
		modules.billing.Automation.RunReconciliation(jobsCtx, func(err error) {
			logger.Warn(ctx, "billing reconciliation failed", "error", err)
		})
	})
	jobs.Go(func() {
		modules.billing.Webhooks.Service.RunRecovery(jobsCtx, func(err error) {
			logger.Warn(ctx, "Paddle event recovery failed", "error", err)
		})
	})

	serverErr := make(chan error, 1)
	go func() {
		logger.Info(ctx, "server listening", "address", httpServer.Addr)
		err := httpServer.ListenAndServe()
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		serverErr <- err
	}()

	select {
	case err := <-serverErr:
		if err != nil {
			return fmt.Errorf("serve HTTP: %w", err)
		}
		return nil
	case err := <-controlErr:
		_ = httpServer.Close()
		return fmt.Errorf("serve control plane: %w", err)
	case <-ctx.Done():
	}

	logger.Info(context.Background(), "server shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown HTTP server: %w", err)
	}
	if err := <-serverErr; err != nil {
		return fmt.Errorf("serve HTTP: %w", err)
	}
	return nil
}
