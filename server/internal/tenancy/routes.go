package tenancy

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/tenancy/credentials"
	"github.com/kegryn/kegryn/server/internal/tenancy/invitations"
	"github.com/kegryn/kegryn/server/internal/tenancy/members"
	"github.com/kegryn/kegryn/server/internal/tenancy/organization"
)

func RegisterRoutes(
	router chi.Router,
	config huma.Config,
	module *Module,
	requireUser func(http.Handler) http.Handler,
	organizationContextAccess func(string) func(http.Handler) http.Handler,
	userOrganizationAccess func(string) func(http.Handler) http.Handler,
) {
	if module.Invitations != nil {
		invitations.RegisterRoutes(
			router,
			config,
			module.Invitations,
			requireUser,
			userOrganizationAccess("members"),
		)
	}
	organization.RegisterRoutes(
		router,
		config,
		module.Organizations.Handler,
		requireUser,
		organizationContextAccess("organization"),
	)

	members.RegisterRoutes(
		router,
		config,
		module.Members.Handler,
		userOrganizationAccess("members"),
	)

	credentials.RegisterRoutes(
		router, config,
		module.Credentials.Handler,
		userOrganizationAccess("credentials"),
	)
}
