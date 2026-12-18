package tenancy

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/platform/email"
	"github.com/kegryn/kegryn/server/internal/tenancy/credentials"
	"github.com/kegryn/kegryn/server/internal/tenancy/invitations"
	"github.com/kegryn/kegryn/server/internal/tenancy/members"
	"github.com/kegryn/kegryn/server/internal/tenancy/organization"
)

type Module struct {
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

func New(
	pool *pgxpool.Pool,
	queries *sqlc.Queries,
	policy *entitlements.Service,
	emails *email.Service,
	acceptURL string,
) *Module {
	organizations := organization.NewRepository(pool, queries)
	organizationService := organization.NewService(organizations, emails)

	membersRepository := members.NewRepository(pool, queries, policy)
	membersService := members.NewService(membersRepository, emails)

	credentialsRepository := credentials.NewRepository(pool, queries)
	credentialsService := credentials.NewService(credentialsRepository, emails)

	return &Module{
		Invitations: invitations.NewHandler(
			invitations.NewService(invitations.NewRepository(pool), emails, acceptURL, policy),
		),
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
