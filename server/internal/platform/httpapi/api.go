package httpapi

import (
	"net/http"
	"path"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/pkg/httputil"
)

const VersionPath = "/v1"

// New shares one schema registry across Chi groups without publishing docs or
// injecting Huma's $schema field into existing responses.
func New(sessionCookie, flowCookie string) huma.Config {
	config := huma.DefaultConfig("Kegryn API", "1.0.0")
	config.OpenAPIPath = ""
	config.DocsPath = ""
	config.SchemasPath = ""
	config.CreateHooks = nil
	config.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		"session":           {Type: "apiKey", In: "cookie", Name: sessionCookie},
		"organizationToken": {Type: "http", Scheme: "bearer"},
		"flow":              {Type: "apiKey", In: "cookie", Name: flowCookie},
	}
	return config
}

type MountedAPI struct {
	huma.API
	prefix string
}

// Mount preserves the middleware and relative paths of an existing Chi group.
func Mount(r chi.Router, config huma.Config, prefix string) MountedAPI {
	return MountedAPI{API: humachi.New(r, config), prefix: path.Join(VersionPath, prefix)}
}

func (a MountedAPI) DocumentOperation(op *huma.Operation) {
	if op.Hidden {
		return
	}
	documented := *op
	documented.Path = path.Join(a.prefix, op.Path)
	a.OpenAPI().AddOperation(&documented)
}

type Success[T any] struct {
	Success bool `json:"success" enum:"true"`
	Data    T    `json:"data"                nullable:"false"`
}

type ErrorResponse struct {
	Success bool              `json:"success" enum:"false"`
	Detail  httputil.ErrorObj `json:"error"`
	status  int
}

func (e *ErrorResponse) Error() string  { return e.Detail.Message }
func (e *ErrorResponse) GetStatus() int { return e.status }

func Failure(err error) error {
	status, detail := httputil.ErrorDetails(err)
	return &ErrorResponse{status: status, Detail: detail}
}

// Huma uses this factory for both generated error schemas and runtime errors.
func init() {
	huma.NewError = func(status int, message string, _ ...error) huma.StatusError {
		code := strings.ToUpper(strings.ReplaceAll(http.StatusText(status), " ", "_"))
		if status >= 500 {
			code = "INTERNAL_ERROR"
			message = "An unexpected error occurred"
		}
		return &ErrorResponse{status: status, Detail: httputil.ErrorObj{Code: code, Message: message}}
	}
}
