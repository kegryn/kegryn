package platform

import (
	"net/netip"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/governance/auditlog"
	"github.com/kegryn/kegryn/server/internal/governance/networking"
	"github.com/kegryn/kegryn/server/internal/governance/retention"
	"github.com/kegryn/kegryn/server/internal/platform/email"
	"github.com/kegryn/kegryn/server/internal/platform/idempotency"
	"github.com/kegryn/kegryn/server/internal/platform/middleware"
	"github.com/kegryn/kegryn/server/internal/platform/storage"
	"github.com/kegryn/kegryn/server/internal/platform/webhooks"
	"github.com/kegryn/kegryn/server/internal/security/encryption"
)

type Module struct {
	Audit       AuditModule
	Idempotency IdempotencyModule
	Networking  NetworkingModule
	Retention   RetentionModule
	Storage     StorageModule
	Webhooks    WebhooksModule
}

type AuditModule struct {
	Repository *auditlog.Repository
	Service    *auditlog.Service
	Handler    *auditlog.Handler
}

type IdempotencyModule struct {
	Repository *idempotency.Repository
	Service    *idempotency.Service
	Middleware *middleware.IdempotencyMiddleware
}

type NetworkingModule struct {
	Repository *networking.Repository
	Service    *networking.Service
	Handler    *networking.Handler
	Middleware *middleware.NetworkingMiddleware
}

type RetentionModule struct {
	Repository *retention.Repository
	Service    *retention.Service
	Handler    *retention.Handler
}

type StorageModule struct {
	Service *storage.Service
	Handler *storage.Handler
}

type WebhooksModule struct {
	Repository *webhooks.Repository
	Service    *webhooks.Service
	Handler    *webhooks.Handler
}

func New(
	db *pgxpool.Pool,
	queries *sqlc.Queries,
	trustedProxies []netip.Prefix,
	cipher *encryption.Cipher,
	policy *entitlements.Service,
	emails *email.Service,
) *Module {
	auditRepository := auditlog.NewRepository(db)
	auditService := auditlog.NewService(auditRepository, policy)

	idempotencyRepository := idempotency.NewRepository(queries)
	idempotencyService := idempotency.NewService(
		idempotencyRepository,
		idempotency.DefaultConfig(),
	)

	networkingRepository := networking.NewRepository(queries)
	networkingService := networking.NewService(networkingRepository)

	retentionRepository := retention.NewRepository(queries)
	retentionService := retention.NewService(retentionRepository, policy)

	webhooksRepository := webhooks.NewRepository(queries)
	webhooksService := webhooks.NewService(webhooksRepository, db, nil)

	storageService := storage.NewService(storage.NewRepository(db), cipher, policy, emails)

	return &Module{
		Audit: AuditModule{
			Repository: auditRepository,
			Service:    auditService,
			Handler:    auditlog.NewHandler(auditService),
		},
		Idempotency: IdempotencyModule{
			Repository: idempotencyRepository,
			Service:    idempotencyService,
			Middleware: middleware.NewIdempotencyMiddleware(idempotencyService),
		},
		Networking: NetworkingModule{
			Repository: networkingRepository,
			Service:    networkingService,
			Handler:    networking.NewHandler(networkingService),
			Middleware: middleware.NewNetworkingMiddleware(
				networkingService,
				trustedProxies,
			),
		},
		Retention: RetentionModule{
			Repository: retentionRepository,
			Service:    retentionService,
			Handler:    retention.NewHandler(retentionService),
		},
		Storage: StorageModule{
			Service: storageService,
			Handler: storage.NewHandler(storageService),
		},
		Webhooks: WebhooksModule{
			Repository: webhooksRepository,
			Service:    webhooksService,
			Handler:    webhooks.NewHandler(webhooksService),
		},
	}
}
