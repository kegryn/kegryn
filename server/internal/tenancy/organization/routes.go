package organization

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
)

const route = "/organizations"

func RegisterRoutes(
	router chi.Router,
	config huma.Config,
	handler *Handler,
	authMiddleware func(http.Handler) http.Handler,
	organizationAccess func(http.Handler) http.Handler,
) {
	router.Route(route, func(r chi.Router) {
		r.Use(authMiddleware)

		r.Post("/", handler.Create)
		RegisterOperations(r, config, handler)
		r.With(organizationAccess).Get("/{organization_id}", handler.Get)
		r.With(organizationAccess).Patch("/{organization_id}", handler.Update)
		r.With(organizationAccess).Post("/{organization_id}/transfer", handler.Transfer)
		r.With(organizationAccess).Delete("/{organization_id}", handler.Delete)
	})
}

func RegisterOperations(r chi.Router, config huma.Config, handler *Handler) {
	api := httpapi.Mount(r, config, route)
	huma.Register(api, huma.Operation{
		OperationID: "listOrganizations",
		Method:      http.MethodGet,
		Path:        "/",
		Summary:     "List active organizations for the signed-in user",
		Tags:        []string{"Organizations"},
		Security:    []map[string][]string{{"session": {}}},
		Errors:      []int{http.StatusUnauthorized},
	}, handler.List)
}
