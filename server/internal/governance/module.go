package governance

import (
	"net/netip"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/governance/auditlog"
	"github.com/kegryn/kegryn/server/internal/governance/networking"
	"github.com/kegryn/kegryn/server/internal/governance/retention"
	"github.com/kegryn/kegryn/server/internal/platform/middleware"
)

type Module struct {
	Audit      AuditModule
	Networking NetworkingModule
	Retention  RetentionModule
}

type AuditModule struct {
	Repository *auditlog.Repository
	Service    *auditlog.Service
	Handler    *auditlog.Handler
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

func New(
	db *pgxpool.Pool,
	queries *sqlc.Queries,
	trustedProxies []netip.Prefix,
	policy *entitlements.Service,
) *Module {
	auditRepository := auditlog.NewRepository(db)
	auditService := auditlog.NewService(auditRepository)

	networkingRepository := networking.NewRepository(queries)
	networkingService := networking.NewService(networkingRepository)

	retentionRepository := retention.NewRepository(queries)
	retentionService := retention.NewService(retentionRepository, policy)

	return &Module{
		Audit: AuditModule{
			Repository: auditRepository,
			Service:    auditService,
			Handler:    auditlog.NewHandler(auditService),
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
	}
}
