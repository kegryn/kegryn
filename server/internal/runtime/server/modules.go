package server

import (
	"context"
	"fmt"
	"time"

	"github.com/kegryn/kegryn/server/internal/commercial"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/identity"
	"github.com/kegryn/kegryn/server/internal/integrations/coturn"
	"github.com/kegryn/kegryn/server/internal/integrations/rustfs"
	"github.com/kegryn/kegryn/server/internal/integrations/kinde"
	"github.com/kegryn/kegryn/server/internal/integrations/postgres"
	opensipsintegration "github.com/kegryn/kegryn/server/internal/integrations/opensips"
	valkeyintegration "github.com/kegryn/kegryn/server/internal/integrations/valkey"
	"github.com/kegryn/kegryn/server/internal/observability/logging"
	"github.com/kegryn/kegryn/server/internal/observability/metrics"
	"github.com/kegryn/kegryn/server/internal/platform"
	"github.com/kegryn/kegryn/server/internal/platform/config"
	"github.com/kegryn/kegryn/server/internal/platform/email"
	"github.com/kegryn/kegryn/server/internal/platform/middleware"
	"github.com/kegryn/kegryn/server/internal/runtime/calling"
	"github.com/kegryn/kegryn/server/internal/security/authn"
	"github.com/kegryn/kegryn/server/internal/security/encryption"
	"github.com/kegryn/kegryn/server/internal/telephony"
	"github.com/kegryn/kegryn/server/internal/telephony/webrtc"
	"github.com/kegryn/kegryn/server/internal/tenancy"
)

type modules struct {
	postgres             *postgres.Client
	opensips             *opensipsintegration.Client
	valkey                *valkeyintegration.Client
	identity             *identity.Module
	tenancy              *tenancy.Module
	platform             *platform.Module
	commercial           *commercial.Module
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
	postgresClient, err := postgres.New(ctx, postgres.DefaultConfig(cfg.DatabaseURL))
	if err != nil {
		return nil, fmt.Errorf("initialize PostgreSQL: %w", err)
	}

	valkeyClient, err := valkeyintegration.New(ctx, valkeyintegration.DefaultConfig(cfg.ValkeyAddress))
	if err != nil {
		postgresClient.Close()
		return nil, fmt.Errorf("initialize Valkey: %w", err)
	}

	var opensipsClient *opensipsintegration.Client
	closeDependencies := func() {
		if opensipsClient != nil {
			_ = opensipsClient.Close()
		}
		_ = valkeyClient.Close()
		postgresClient.Close()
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
	turnService, err := webrtc.NewService(coturnClient, valkeyClient)
	if err != nil {
		closeDependencies()
		return nil, fmt.Errorf("initialize TURN credentials: %w", err)
	}

	queries := sqlc.New(postgresClient.Pool())
	kindeClient, err := kinde.New(ctx, cfg.Kinde, cfg.FrontendURL+"/api/v1/auth/callback", cfg.IsDevelopment())
	if err != nil {
		closeDependencies()
		return nil, fmt.Errorf("initialize Kinde: %w", err)
	}
	identityModule := identity.New(queries, cfg.IsDevelopment(), postgresClient.Pool(), kindeClient, credentialCipher, cfg.FrontendURL)
	tenancyModule := tenancy.New(queries)
	invitationURL := cfg.FrontendURL + "/invitations/accept"
	tenancyModule.ConfigureEmail(postgresClient.Pool(), email.NewService(credentialCipher), invitationURL)
	trustedProxies, err := cfg.TrustedProxyPrefixes()
	if err != nil {
		closeDependencies()
		return nil, err
	}
	platformModule := platform.New(
		postgresClient.Pool(),
		queries,
		trustedProxies,
	)
	commercialModule := commercial.New(queries, commercial.Dependencies{
		Database:    postgresClient.Pool(),
		FrontendURL: cfg.FrontendURL,
	})
	platformModule.Retention.Service.SetPlanRetentionResolver(
		commercialModule.Limits.Service.RetentionDays,
	)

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

	metricsRegistry := metrics.New(valkeyClient)
	telephonyModule, err := telephony.New(telephony.Dependencies{
		DB:                postgresClient.Pool(),
		Queries:           queries,
		OpenSIPS:          opensipsClient,
		CallsController:   calling.NewController(),
		CallsChannelStore: calling.NewChannelStore(valkeyClient),
		CallsAdmission:    calling.NewAdmissionLimiter(valkeyClient),
		CredentialCipher:  credentialCipher,
		WebRTCService:     turnService,
		RecordingStorage:  recordingStorage,
		Metrics:           metricsRegistry,
	})
	if err != nil {
		closeDependencies()
		return nil, fmt.Errorf("initialize telephony: %w", err)
	}

	opensipsEvents, err := opensipsClient.ListenEvents("0.0.0.0:5069", telephonyModule.Calls.Consumer.HandleOpenSIPSEvent)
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
	telephonyModule.Calls.Service.SetPlanConcurrencyResolver(
		commercialModule.Limits.Service.MaxConcurrentCalls,
	)

	telephonyModule.Trunks.Service.SetPlanTrunkLimit(
		commercialModule.Limits.Service.MaxSIPTrunks,
	)

	resolver := authn.NewResolver(identityModule.Session.Service, tenancyModule.Credentials.Service)
	authMiddleware := middleware.NewAuthnMiddleware(resolver)
	organizationMiddleware := middleware.NewOrganizationMiddleware(queries)

	rateLimitStore, err := valkeyClient.NewRateLimitStore()
	if err != nil {
		closeDependencies()
		return nil, fmt.Errorf("initialize rate limit store: %w", err)
	}
	rateLimitMiddleware, err := middleware.NewRateLimitMiddleware(rateLimitStore)
	if err != nil {
		closeDependencies()
		return nil, fmt.Errorf("initialize rate limit middleware: %w", err)
	}

	return &modules{
		postgres:             postgresClient,
		opensips:             opensipsClient,
		valkey:                valkeyClient,
		identity:             identityModule,
		tenancy:              tenancyModule,
		platform:             platformModule,
		commercial:           commercialModule,
		ai:                   aiModule,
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

func (m *modules) close(logger *logging.Logger) {
	if m == nil {
		return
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
		if err := m.valkey.Close(); err != nil {
			logger.Warn(context.Background(), "close Valkey", "error", err)
		}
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
