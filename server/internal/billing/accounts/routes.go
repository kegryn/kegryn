package accounts

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
)

func Register(
	api httpapi.MountedAPI,
	route httpapi.Route,
	handler func(http.ResponseWriter, *http.Request, uuid.UUID),
) {
	route.Tag = "Billing"
	route.Security = "session"
	route.Parameters = append(route.Parameters, &huma.Param{
		Name:     "X-Organization-ID",
		In:       "header",
		Required: true,
		Schema:   &huma.Schema{Type: "string", Format: "uuid"},
	})
	route.Errors = append(route.Errors, 400, 404)
	route.ErrorBodies = map[int]any{400: httpapi.ErrorResponse{}, 404: httpapi.ErrorResponse{}}
	route.Register(api, WithOrganization(handler))
}
