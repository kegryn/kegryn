package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/kegryn/kegryn/server/internal/observability"
	"github.com/kegryn/kegryn/server/internal/observability/metrics"
	"github.com/kegryn/kegryn/server/internal/platform/config"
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

	controlErr := make(chan error, 1)
	if len(modules.workers) > 0 {
		const tlsDir = "/run/kegryn/runtime-tls"
		control, err := transport.New(tlsDir+"/ca.crt", tlsDir+"/control-server.pem", modules.postgres.Pool(), modules.metrics, modules.billing)
		if err != nil {
			return fmt.Errorf("initialize control plane: %w", err)
		}
		transport.RegisterMedia(control, modules.postgres.Pool(), modules.queries, modules.runtime.Sessions)
		listener, err := transport.Listen(":8091")
		if err != nil {
			return fmt.Errorf("listen control plane: %w", err)
		}
		defer func() {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			transport.Shutdown(shutdownCtx, control)
		}()
		recoveryCtx, stopRecovery := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() {
			defer close(done)
			job := sessions.NewRecoveryJob(modules.postgres.Pool(), modules.queries)
			job.Serve(recoveryCtx, func(err error) {
				logger.Warn(ctx, "runtime recovery failed", "error", err)
			})
		}()
		defer func() {
			stopRecovery()
			<-done
		}()
		go func() { controlErr <- control.Serve(listener) }()
	}

	jobsCtx, stopJobs := context.WithCancel(ctx)
	var jobs sync.WaitGroup
	defer func() {
		stopJobs()
		jobs.Wait()
	}()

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
