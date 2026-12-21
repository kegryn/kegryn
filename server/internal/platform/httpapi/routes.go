package httpapi

import (
	"net/http"
	"reflect"
	"strconv"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
)

// Route uses Huma's Chi adapter directly for handlers that own strict JSON
// decoding, cookie rotation and multiple success or error representations.
type Route struct {
	ID               string
	Method           string
	Path             string
	Tag              string
	Security         string
	OptionalSecurity bool
	Input            any
	Output           any
	Parameters       []*huma.Param
	Errors           []int
	NoContent        bool
	ErrorBodies      map[int]any
}

func (r Route) Register(api MountedAPI, handler http.HandlerFunc) {
	op := &huma.Operation{
		Method:      r.Method,
		Path:        r.Path,
		OperationID: r.ID,
		Tags:        []string{r.Tag},
		Parameters:  r.Parameters,
		Responses:   map[string]*huma.Response{},
	}
	if r.Security != "" {
		op.Security = []map[string][]string{{r.Security: {}}}
		if r.OptionalSecurity {
			op.Security = append(op.Security, map[string][]string{})
		}
	}
	content := func(model any) map[string]*huma.MediaType {
		schema := api.OpenAPI().Components.Schemas.Schema(reflect.TypeOf(model), true, "")
		return map[string]*huma.MediaType{"application/json": {Schema: schema}}
	}
	if r.Input != nil {
		op.RequestBody = &huma.RequestBody{Required: true, Content: content(r.Input)}
	}
	if r.Output != nil {
		op.Responses["200"] = &huma.Response{Description: "OK", Content: content(r.Output)}
	}
	if r.Output == nil || r.NoContent {
		op.Responses["204"] = &huma.Response{Description: "No Content"}
	}
	for _, code := range append([]int{401, 403, 429, 500}, r.Errors...) {
		op.Responses[strconv.Itoa(code)] = &huma.Response{Description: http.StatusText(code)}
	}
	for status, model := range r.ErrorBodies {
		op.Responses[strconv.Itoa(status)].Content = content(model)
	}
	if r.Security == "session" {
		op.Responses["401"].Content = content(ErrorResponse{})
		op.Responses["500"].Content = content(ErrorResponse{})
	}
	op.Responses["403"].Content = content(ErrorResponse{})
	api.DocumentOperation(op)
	api.Adapter().Handle(op, api.Middlewares().Handler(func(ctx huma.Context) {
		req, w := humachi.Unwrap(ctx)
		w.Header().Set("Cache-Control", "no-store")
		handler(w, req)
	}))
}
