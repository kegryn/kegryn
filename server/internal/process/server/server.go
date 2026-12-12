package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/kegryn/kegryn/server/internal/runtime/transport"
	"time"

	"github.com/kegryn/kegryn/server/internal/observability/logging"
	"github.com/kegryn/kegryn/server/internal/platform/config"
)

func Run(ctx context.Context) error {
	logger := logging.New().With("process", "server")

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}

	if err := cfg.ValidateForServer(); err != nil {
		return fmt.Errorf("validate configuration: %w", err)
	}

	modules, err := newModules(ctx, cfg)
	if err != nil {
		return err
	}
	defer modules.close(logger)
	if err := modules.startOpenSIPSEvents(ctx, logger); err != nil {
		return fmt.Errorf("start OpenSIPS call events: %w", err)
	}

	httpServer := &http.Server{
		Addr:              ":8080",
		Handler:           newRouter(cfg, logger, modules),
		ReadHeaderTimeout: 10 * time.Second,
	}

	controlErr := make(chan error, 1)
	if modules.runtime != nil {
		const tlsDir = "/run/kegryn/runtime-tls"
		control, err := transport.New(tlsDir+"/ca.crt", tlsDir+"/control-server.pem")
		if err != nil {
			return fmt.Errorf("initialize control plane: %w", err)
		}
		listener, err := transport.Listen(":8091")
		if err != nil {
			return fmt.Errorf("listen control plane: %w", err)
		}
		defer func() {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			transport.Shutdown(shutdownCtx, control)
		}()
		go func() { controlErr <- control.Serve(listener) }()
	}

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
