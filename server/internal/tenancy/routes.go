package tenancy

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/tenancy/credentials"
	"github.com/kegryn/kegryn/server/internal/tenancy/invitations"
	"github.com/kegryn/kegryn/server/internal/tenancy/members"
	"github.com/kegryn/kegryn/server/internal/tenancy/organization"
)

func RegisterRoutes(
	router chi.Router,
	module *Module,
	requireUser func(http.Handler) http.Handler,
	organizationContextAccess func(string) func(http.Handler) http.Handler,
	userOrganizationAccess func(string) func(http.Handler) http.Handler,
) {
	if module.Invitations != nil {
		invitations.RegisterRoutes(
			router,
			module.Invitations,
			requireUser,
			userOrganizationAccess("members"),
		)
	}
	organization.RegisterRoutes(
		router,
		module.Organizations.Handler,
		requireUser,
		organizationContextAccess("organization"),
	)

	members.RegisterRoutes(
		router,
		module.Members.Handler,
		userOrganizationAccess("members"),
	)

	credentials.RegisterRoutes(
		router,
		module.Credentials.Handler,
		userOrganizationAccess("credentials"),
	)
}
