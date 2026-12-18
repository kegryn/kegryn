package tenancy

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/notifications/alerts"
	"github.com/kegryn/kegryn/server/internal/platform/email"
	"github.com/kegryn/kegryn/server/internal/tenancy/credentials"
	"github.com/kegryn/kegryn/server/internal/tenancy/invitations"
	"github.com/kegryn/kegryn/server/internal/tenancy/members"
	"github.com/kegryn/kegryn/server/internal/tenancy/organization"
)

type Module struct {
	policy        *entitlements.Service
	Invitations   *invitations.Handler
	Organizations OrganizationModule
	Members       MembersModule
	Credentials   CredentialsModule
}

type OrganizationModule struct {
	Repository *organization.Repository
	Service    *organization.Service
	Handler    *organization.Handler
}

type MembersModule struct {
	Repository *members.Repository
	Service    *members.Service
	Handler    *members.Handler
}

type CredentialsModule struct {
	Repository *credentials.Repository
	Service    *credentials.Service
	Handler    *credentials.Handler
}

func New(pool *pgxpool.Pool, queries *sqlc.Queries, policy *entitlements.Service) *Module {
	organizations := organization.NewRepository(pool, queries)
	organizationService := organization.NewService(organizations)

	membersRepository := members.NewRepository(pool, queries, policy)
	membersService := members.NewService(membersRepository)

	credentialsRepository := credentials.NewRepository(pool, queries)
	credentialsService := credentials.NewService(credentialsRepository)

	return &Module{
		policy: policy,
		Organizations: OrganizationModule{
			Repository: organizations,
			Service:    organizationService,
			Handler:    organization.NewHandler(organizationService),
		},
		Members: MembersModule{
			Repository: membersRepository,
			Service:    membersService,
			Handler:    members.NewHandler(membersService),
		},
		Credentials: CredentialsModule{
			Repository: credentialsRepository,
			Service:    credentialsService,
			Handler:    credentials.NewHandler(credentialsService),
		},
	}
}

func (m *Module) ConfigureEmail(pool *pgxpool.Pool, emails *email.Service, acceptURL string, notices *alerts.Service) {
	m.Credentials.Repository.Alerts = notices
	m.Members.Repository.Alerts = notices
	m.Organizations.Repository.Alerts = notices
	repo := invitations.NewRepository(pool)
	service := invitations.NewService(repo, emails, acceptURL, m.policy)
	service.Alerts = notices
	m.Invitations = invitations.NewHandler(service)
}
