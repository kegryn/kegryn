package httpapi

import (
	"net/http"
	"path"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/pkg/httputil"
)

const VersionPath = "/v1"

// Cookie names shared by the identity handlers and the contract security schemes.
const (
	SessionCookie = "__Host-kegryn"
	FlowCookie    = "__Host-kegryn-flow"
)

// contract is the single OpenAPI registry shared by every route package.
var contract = newContract()

func newContract() huma.Config {
	config := huma.DefaultConfig("Kegryn API", "1.0.0")
	config.OpenAPIPath = ""
	config.DocsPath = ""
	config.SchemasPath = ""
	config.CreateHooks = nil
	config.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		"session":           {Type: "apiKey", In: "cookie", Name: SessionCookie},
		"organizationToken": {Type: "http", Scheme: "bearer"},
		"flow":              {Type: "apiKey", In: "cookie", Name: FlowCookie},
	}
	return config
}

// Mount binds a Chi group to the shared contract. Huma documents the routes;
// Chi serves them.
type MountedAPI struct {
	router chi.Router
	prefix string
}

func Mount(r chi.Router, prefix string) MountedAPI {
	return MountedAPI{router: r, prefix: path.Join(VersionPath, prefix)}
}

// OpenAPI returns the shared document for contract generation.
func OpenAPI() *huma.OpenAPI {
	return contract.OpenAPI
}

func (a MountedAPI) DocumentOperation(op *huma.Operation) {
	if op.Hidden {
		return
	}
	documented := *op
	documented.Path = path.Join(a.prefix, op.Path)
	contract.OpenAPI.AddOperation(&documented)
}

// Handle serves a route on the Chi group without documenting it.
func (a MountedAPI) Handle(method, route string, handler http.HandlerFunc) {
	a.router.Method(method, route, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		handler(w, r)
	}))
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
