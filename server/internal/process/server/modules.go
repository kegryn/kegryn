package server

import (
	"context"
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	"github.com/kegryn/kegryn/server/internal/billing"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/identity"
	"github.com/kegryn/kegryn/server/internal/integrations/coturn"
	opensipsintegration "github.com/kegryn/kegryn/server/internal/integrations/opensips"
	"github.com/kegryn/kegryn/server/internal/integrations/paddle"
	"github.com/kegryn/kegryn/server/internal/integrations/postgres"
	"github.com/kegryn/kegryn/server/internal/integrations/reloop"
	runtimeintegration "github.com/kegryn/kegryn/server/internal/integrations/runtime"
	valkeyintegration "github.com/kegryn/kegryn/server/internal/integrations/valkey"
	"github.com/kegryn/kegryn/server/internal/notifications/alerts"
	"github.com/kegryn/kegryn/server/internal/observability/logging"
	"github.com/kegryn/kegryn/server/internal/observability/metrics"
	"github.com/kegryn/kegryn/server/internal/platform"
	"github.com/kegryn/kegryn/server/internal/platform/config"
	"github.com/kegryn/kegryn/server/internal/platform/email"
	"github.com/kegryn/kegryn/server/internal/platform/middleware"
	runtimeapi "github.com/kegryn/kegryn/server/internal/runtime"
	"github.com/kegryn/kegryn/server/internal/security/authn"
	"github.com/kegryn/kegryn/server/internal/security/encryption"
	"github.com/kegryn/kegryn/server/internal/telephony"
	"github.com/kegryn/kegryn/server/internal/telephony/webrtc"
	"github.com/kegryn/kegryn/server/internal/tenancy"
)

type modules struct {
	billing              *billing.Module
	postgres             *postgres.Client
	opensips             *opensipsintegration.Client
	valkey               *valkeyintegration.Client
	workers              []*runtimeintegration.Client
	identity             *identity.Module
	tenancy              *tenancy.Module
	platform             *platform.Module
	runtime              *runtimeapi.Module
	telephony            *telephony.Module
	authn                *middleware.AuthnMiddleware
	organizationsContext *middleware.OrganizationMiddleware
	rateLimit            *middleware.RateLimitMiddleware
	metrics              *metrics.Registry
	queries              *sqlc.Queries
	credentialCipher     *encryption.Cipher
	opensipsEvents       *opensipsintegration.EventListener
}

func newModules(ctx context.Context, cfg config.Config) (*modules, error) {
	if !email.ValidURL(cfg.FrontendURL) {
		return nil, fmt.Errorf("invalid FRONTEND_URL for transactional email")
	}
	billingCatalog, err := plans.NewCatalog(cfg.BillingCatalog)
	if err != nil {
		return nil, fmt.Errorf("initialize billing catalog: %w", err)
	}
	reloopClient, err := reloop.NewClient(cfg.ReloopKey, cfg.ReloopFrom)
	if err != nil {
		return nil, fmt.Errorf("initialize Reloop: %w", err)
	}
	paddleClient, err := paddle.NewClient(cfg.Paddle)
	if err != nil {
		return nil, fmt.Errorf("initialize Paddle: %w", err)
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

	var opensipsClient *opensipsintegration.Client
	var workers []*runtimeintegration.Client
	closeDependencies := func() {
		for _, worker := range workers {
			_ = worker.Close()
		}
		if opensipsClient != nil {
			_ = opensipsClient.Close()
		}
		valkeyClient.Close()
		postgresClient.Close()
	}
	workers, err = newRuntimeClients()
	if err != nil {
		closeDependencies()
		return nil, fmt.Errorf("initialize Python runtime integration: %w", err)
	}
	opensipsClient, err = opensipsintegration.New(ctx, opensipsintegration.DefaultConfig(cfg.OpenSIPSMIURL))
	if err != nil {
		closeDependencies()
		return nil, fmt.Errorf("initialize OpenSIPS MI: %w", err)
	}

	credentialCipher, err := encryption.New(cfg.EncryptionKey)
	if err != nil {
		closeDependencies()
		return nil, fmt.Errorf("initialize trunk credential encryption: %w", err)
	}

	coturnClient, err := coturn.New(coturn.Config{
		AuthSecret: cfg.TURNAuthSecret,
		URLs:       cfg.TURNPublicURLs,
	})
	if err != nil {
		closeDependencies()
		return nil, fmt.Errorf("initialize Coturn integration: %w", err)
	}
	turnService, err := webrtc.NewService(coturnClient, valkeyClient, sqlc.New(postgresClient.Pool()))
	if err != nil {
		closeDependencies()
		return nil, fmt.Errorf("initialize TURN credentials: %w", err)
	}

	queries := sqlc.New(postgresClient.Pool())
	mailQueue := email.NewService(credentialCipher, cfg.FrontendURL)
	billingNotices := alerts.New(mailQueue)
	billingModule := billing.New(postgresClient.Pool(), paddleClient, billingCatalog)
	billingModule.Automation.Alerts = billingNotices
	billingModule.Automation.Emails = mailQueue
	billingModule.Webhooks.Service.Emails = mailQueue
	policy := billingModule.Entitlements

	tenancyModule := tenancy.New(postgresClient.Pool(), queries, policy)
	invitationURL := cfg.FrontendURL + "/invitations/accept"
	tenancyModule.ConfigureEmail(postgresClient.Pool(), mailQueue, invitationURL)
	trustedProxies, err := cfg.TrustedProxyPrefixes()
	if err != nil {
		closeDependencies()
		return nil, err
	}
	platformModule := platform.New(
		postgresClient.Pool(),
		queries,
		trustedProxies,
		credentialCipher,
		policy,
	)

	metricsRegistry := metrics.New(valkeyClient)
	telephonyModule, err := telephony.New(telephony.Dependencies{
		Policy:           policy,
		DB:               postgresClient.Pool(),
		Queries:          queries,
		OpenSIPS:         opensipsClient,
		CredentialCipher: credentialCipher,
		WebRTCService:    turnService,
		RecordingStorage: platformModule.Storage.Service,
	})
	if err != nil {
		closeDependencies()
		return nil, fmt.Errorf("initialize telephony: %w", err)
	}

	opensipsEvents, err := opensipsClient.ListenEvents(
		"0.0.0.0:5069",
		telephonyModule.Calls.Consumer.HandleOpenSIPSEvent,
	)
	if err != nil {
		closeDependencies()
		return nil, fmt.Errorf("initialize OpenSIPS event listener: %w", err)
	}

	sipPolicy, err := cfg.SIPEgressPolicy()
	if err != nil {
		closeDependencies()
		return nil, err
	}
	telephonyModule.Calls.Service.SetEgressPolicy(sipPolicy)
	rateLimitStore, err := valkeyClient.NewRateLimitStore()
	if err != nil {
		closeDependencies()
		return nil, fmt.Errorf("initialize rate limit store: %w", err)
	}
	rateLimitMiddleware, err := middleware.NewRateLimitMiddleware(rateLimitStore, trustedProxies...)
	if err != nil {
		closeDependencies()
		return nil, fmt.Errorf("initialize rate limit middleware: %w", err)
	}

	identityModule, err := identity.New(ctx, postgresClient.Pool(), cfg, rateLimitStore, reloopClient, mailQueue)
	if err != nil {
		closeDependencies()
		return nil, fmt.Errorf("initialize identity: %w", err)
	}
	resolver := authn.NewResolver(identityModule.Sessions.Service, tenancyModule.Credentials.Service)
	authMiddleware := middleware.NewAuthnMiddleware(resolver)
	organizationMiddleware := middleware.NewOrganizationMiddleware(queries)
	return &modules{
		billing:              billingModule,
		workers:              workers,
		postgres:             postgresClient,
		opensips:             opensipsClient,
		valkey:               valkeyClient,
		identity:             identityModule,
		tenancy:              tenancyModule,
		platform:             platformModule,
		runtime:              runtimeapi.New(postgresClient.Pool(), queries, credentialCipher, workers, policy),
		telephony:            telephonyModule,
		authn:                authMiddleware,
		organizationsContext: organizationMiddleware,
		rateLimit:            rateLimitMiddleware,
		metrics:              metricsRegistry,
		queries:              queries,
		credentialCipher:     credentialCipher,
		opensipsEvents:       opensipsEvents,
	}, nil
}

func newRuntimeClients() ([]*runtimeintegration.Client, error) {
	const tlsDir = "/run/kegryn/runtime-tls"
	if _, err := os.Stat(tlsDir); os.IsNotExist(err) {
		return nil, nil
	} else if err != nil {
		return nil, fmt.Errorf("check managed runtime TLS directory: %w", err)
	}

	addresses := os.Getenv("RUNTIME_ENDPOINTS")
	if addresses == "" {
		addresses = "runtime:8090"
	}
	var clients []*runtimeintegration.Client
	for _, address := range strings.Split(addresses, ",") {
		address = strings.TrimSpace(address)
		host, port, err := net.SplitHostPort(address)
		if err != nil || host == "" || port != "8090" {
			return clients, fmt.Errorf("invalid runtime endpoint %q", address)
		}
		clientConfig := runtimeintegration.DefaultConfig(address)
		clientConfig.ServerName = "runtime"
		clientConfig.CAFile = tlsDir + "/ca.crt"
		clientConfig.CertFile = tlsDir + "/client.pem"
		clientConfig.KeyFile = clientConfig.CertFile
		client, err := runtimeintegration.New(clientConfig)
		if err != nil {
			return clients, err
		}
		clients = append(clients, client)
	}
	return clients, nil
}

func (m *modules) close(logger *logging.Logger) {
	if m == nil {
		return
	}
	for _, worker := range m.workers {
		if err := worker.Close(); err != nil {
			logger.Warn(context.Background(), "close Python runtime client", "error", err)
		}
	}
	if m.opensipsEvents != nil {
		if err := m.opensipsEvents.Close(); err != nil {
			logger.Warn(context.Background(), "close OpenSIPS event listener", "error", err)
		}
	}
	if m.opensips != nil {
		if err := m.opensips.Close(); err != nil {
			logger.Warn(context.Background(), "close OpenSIPS MI", "error", err)
		}
	}
	if m.valkey != nil {
		m.valkey.Close()
	}
	if m.postgres != nil {
		m.postgres.Close()
	}
}

func (m *modules) startOpenSIPSEvents(ctx context.Context, logger *logging.Logger) error {
	if m == nil || m.opensips == nil || m.opensipsEvents == nil {
		return fmt.Errorf("OpenSIPS event integration is not initialized")
	}
	const socket = "udp:server:5069"
	subscribe := func() error {
		for _, name := range []string{"E_KEGRYN_SIP_REPLY", "E_KEGRYN_DIALOG"} {
			if err := m.opensips.SubscribeEvent(ctx, name, socket, 24*time.Hour); err != nil {
				return fmt.Errorf("subscribe to OpenSIPS event %s: %w", name, err)
			}
		}
		return nil
	}
	if err := subscribe(); err != nil {
		return err
	}
	go func() {
		ticker := time.NewTicker(12 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := subscribe(); err != nil {
					logger.Warn(ctx, "renew OpenSIPS event subscriptions", "error", err)
				}
			}
		}
	}()
	go func() {
		if err := m.opensipsEvents.Serve(ctx); err != nil {
			logger.Warn(context.Background(), "OpenSIPS event listener stopped", "error", err)
		}
	}()
	return nil
}
