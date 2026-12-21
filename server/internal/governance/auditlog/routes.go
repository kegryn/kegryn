package auditlog

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
	"github.com/kegryn/kegryn/server/pkg/listquery"
)

func RegisterRoutes(router chi.Router, config huma.Config, h *Handler, auth func(http.Handler) http.Handler) {
	const prefix = "/audit-events"
	router.Route(prefix, func(r chi.Router) {
		r.Use(auth)
		api := httpapi.Mount(r, config, prefix)

		httpapi.Route{
			ID:                "listAuditEvents",
			Tag:               "Audit",
			Method:            http.MethodGet,
			Path:              "/",
			OrganizationToken: true,
			Parameters: append(
				httpapi.PageParams("occurred_at", "action"),
				&huma.Param{Name: "action", In: "query", Schema: &huma.Schema{Type: "string"}},
				&huma.Param{
					Name:   "actor_type",
					In:     "query",
					Schema: &huma.Schema{Type: "string", Enum: []any{"user", "organization_token"}},
				},
				&huma.Param{
					Name:   "actor_id",
					In:     "query",
					Schema: &huma.Schema{Type: "string", Format: "uuid"},
				},
				&huma.Param{Name: "target_type", In: "query", Schema: &huma.Schema{Type: "string"}},
				&huma.Param{
					Name:   "target_id",
					In:     "query",
					Schema: &huma.Schema{Type: "string", Format: "uuid"},
				},
				&huma.Param{Name: "search", In: "query", Schema: &huma.Schema{Type: "string"}},
			),
			Output: listquery.Result[Event]{},
		}.RegisterOrganization(api, h.List)
	})
}
