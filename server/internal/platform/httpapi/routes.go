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
	ID                string
	Method            string
	Path              string
	Tag               string
	Security          string
	OptionalSecurity  bool
	OrganizationToken bool
	Input             any
	Output            any
	BinaryTypes       []string
	Status            int
	Summary           string
	Parameters        []*huma.Param
	Errors            []int
	NoContent         bool
	OmitDefaultErrors bool
	ErrorBodies       map[int]any
}

func (r Route) operation(api MountedAPI) *huma.Operation {
	op := &huma.Operation{
		Method:      r.Method,
		Path:        r.Path,
		OperationID: r.ID,
		Summary:     r.Summary,
		Tags:        []string{r.Tag},
		Parameters:  r.Parameters,
		Responses:   map[string]*huma.Response{},
	}
	if metadata, ok := developerOperationMetadata[r.ID]; ok {
		if op.Summary == "" {
			op.Summary = metadata.Summary
		}
		op.Description = metadata.Description
	}
	if r.Security != "" {
		op.Security = []map[string][]string{{r.Security: {}}}
		if r.OrganizationToken {
			op.Security = append(op.Security, map[string][]string{"organizationToken": {}})
		}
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
		status := r.Status
		if status == 0 {
			status = http.StatusOK
		}
		op.Responses[strconv.Itoa(status)] = &huma.Response{
			Description: http.StatusText(status),
			Content:     content(r.Output),
		}
	}
	if len(r.BinaryTypes) > 0 {
		media := make(map[string]*huma.MediaType, len(r.BinaryTypes))
		for _, kind := range r.BinaryTypes {
			media[kind] = &huma.MediaType{Schema: &huma.Schema{Type: "string", Format: "binary"}}
		}
		op.Responses["200"] = &huma.Response{Description: http.StatusText(http.StatusOK), Content: media}
	} else if r.Output == nil && r.Status != 0 {
		op.Responses[strconv.Itoa(r.Status)] = &huma.Response{Description: http.StatusText(r.Status)}
	} else if r.Output == nil || r.NoContent {
		op.Responses["204"] = &huma.Response{Description: "No Content"}
	}
	codes := []int{401, 403, 429, 500}
	if r.OmitDefaultErrors {
		codes = nil
	}
	for _, code := range append(codes, r.Errors...) {
		op.Responses[strconv.Itoa(code)] = &huma.Response{Description: http.StatusText(code)}
	}
	for status, model := range r.ErrorBodies {
		op.Responses[strconv.Itoa(status)].Content = content(model)
	}
	if r.Security == "session" {
		for _, code := range []string{"401", "500"} {
			if response := op.Responses[code]; response != nil {
				response.Content = content(ErrorResponse{})
			}
		}
	}
	if response := op.Responses["403"]; response != nil {
		response.Content = content(ErrorResponse{})
	}
	return op
}

func (r Route) Register(api MountedAPI, handler http.HandlerFunc) {
	op := r.operation(api)
	api.DocumentOperation(op)
	api.Adapter().Handle(op, api.Middlewares().Handler(func(ctx huma.Context) {
		req, w := humachi.Unwrap(ctx)
		w.Header().Set("Cache-Control", "no-store")
		handler(w, req)
	}))
}

// Document records the contract without registering a Chi route. Use it for
// handlers that keep a fixed path outside the mounted API prefix.
func (r Route) Document(api MountedAPI) {
	api.DocumentOperation(r.operation(api))
}

// RegisterSession documents the standard httputil error envelope. The parent
// Chi group enforces the session and resource permissions.
func (r Route) RegisterSession(api MountedAPI, handler http.HandlerFunc) {
	r.Security = "session"
	r.ErrorBodies = map[int]any{}
	for _, status := range r.Errors {
		r.ErrorBodies[status] = ErrorResponse{}
	}
	r.Register(api, handler)
}

func OrganizationParams(ids ...string) []*huma.Param {
	params := []*huma.Param{
		{
			Name:        "X-Organization-ID",
			In:          "header",
			Required:    true,
			Description: "Must match organization_id.",
			Schema:      &huma.Schema{Type: "string", Format: "uuid"},
		},
	}
	for _, id := range append([]string{"organization_id"}, ids...) {
		params = append(
			params,
			&huma.Param{
				Name:     id,
				In:       "path",
				Required: true,
				Schema:   &huma.Schema{Type: "string", Format: "uuid"},
			},
		)
	}
	return params
}

func PageParams(sort ...any) []*huma.Param {
	return pageParams(true, sort)
}

func SortableParams(sort ...any) []*huma.Param {
	return pageParams(false, sort)
}

func pageParams(dates bool, sort []any) []*huma.Param {
	params := []*huma.Param{
		{
			Name:   "limit",
			In:     "query",
			Schema: &huma.Schema{Type: "integer", Minimum: new(1.0), Maximum: new(100.0)},
		},
		{Name: "offset", In: "query", Schema: &huma.Schema{Type: "integer", Minimum: new(0.0)}},
	}
	if dates {
		params = append(params,
			&huma.Param{Name: "from", In: "query", Schema: &huma.Schema{Type: "string", Format: "date-time"}},
			&huma.Param{Name: "to", In: "query", Schema: &huma.Schema{Type: "string", Format: "date-time"}},
		)
	}
	return append(
		params,
		&huma.Param{
			Name:   "order",
			In:     "query",
			Schema: &huma.Schema{Type: "string", Enum: []any{"asc", "desc"}},
		},
		&huma.Param{Name: "sort", In: "query", Schema: &huma.Schema{Type: "string", Enum: sort}},
	)
}

// RegisterOrganization describes the access policy enforced by the Chi group.
// A scoped bearer token supplies its own organization. Sessions require the header.
func (r Route) RegisterOrganization(api MountedAPI, handler http.HandlerFunc) {
	description := "Organization ID for the current session."
	if r.OrganizationToken {
		description += " Omit when using an organization bearer token."
	}
	r.Parameters = append(r.Parameters, &huma.Param{
		Name:        "X-Organization-ID",
		In:          "header",
		Required:    !r.OrganizationToken,
		Description: description,
		Schema:      &huma.Schema{Type: "string", Format: "uuid"},
	})
	r.Errors = append(r.Errors, 400, 404)
	r.RegisterSession(api, handler)
}

func UUIDPath(name string) *huma.Param {
	return &huma.Param{
		Name:     name,
		In:       "path",
		Required: true,
		Schema:   &huma.Schema{Type: "string", Format: "uuid"},
	}
}

func IdempotencyKey() *huma.Param {
	return &huma.Param{
		Name:        "Idempotency-Key",
		In:          "header",
		Description: "Reuse the same key when retrying the same operation.",
		Schema:      &huma.Schema{Type: "string", MinLength: new(1), MaxLength: new(255)},
	}
}
