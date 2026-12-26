package tools

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// CompileSchema validates a schema and returns an immutable validator.
func CompileSchema(raw []byte) (*CompiledSchema, error) {
	root, err := compileSchema(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidSchema, err)
	}
	return &CompiledSchema{root: root}, nil
}

// ValidateSchema checks the restricted tool schema profile, not authorization.
func ValidateSchema(raw []byte) error {
	_, err := CompileSchema(raw)
	return err
}

// ValidateArguments is a convenience wrapper. Runtime callers should retain
// the compiled schema and validate only after capability authorization.
func ValidateArguments(schema, arguments []byte) error {
	s, err := CompileSchema(schema)
	if err != nil {
		return ErrInvalidSchema
	}
	return s.Validate(arguments)
}

// Validate checks arguments without recompiling or modifying the schema.
func (s *CompiledSchema) Validate(arguments []byte) error {
	if s == nil || s.root == nil {
		return ErrInvalidSchema
	}
	v, err := decodeToolJSON(arguments)
	if err != nil {
		return ErrInvalidArguments
	}
	if err := checkValue(s.root, v); err != nil {
		return ErrInvalidArguments
	}
	return nil
}

type schemaNode struct {
	kind             string
	properties       map[string]*schemaNode
	required         map[string]bool
	items            *schemaNode
	uniqueItems      bool
	enum             []any
	min, max         *big.Rat
	minSize, maxSize int
	pattern          *regexp.Regexp
	format           string
}

func decodeToolJSON(raw []byte) (any, error) {
	if len(raw) > maxSchemaBytes || !utf8.Valid(raw) {
		return nil, fmt.Errorf("invalid JSON size or encoding")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	v, err := readToolJSON(d, 0)
	if err != nil {
		return nil, err
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, fmt.Errorf("trailing JSON data")
	}
	return v, nil
}

func readToolJSON(d *json.Decoder, depth int) (any, error) {
	if depth > 32 {
		return nil, fmt.Errorf("JSON nesting limit exceeded")
	}
	t, err := d.Token()
	if err != nil {
		return nil, err
	}
	switch t {
	case json.Delim('{'):
		m := map[string]any{}
		for d.More() {
			k, err := d.Token()
			if err != nil {
				return nil, err
			}
			key, ok := k.(string)
			if !ok {
				return nil, fmt.Errorf("invalid object key")
			}
			if _, exists := m[key]; exists {
				return nil, fmt.Errorf("duplicate object key")
			}
			v, err := readToolJSON(d, depth+1)
			if err != nil {
				return nil, err
			}
			m[key] = v
		}
		_, err := d.Token()
		return m, err
	case json.Delim('['):
		a := []any{}
		for d.More() {
			v, err := readToolJSON(d, depth+1)
			if err != nil {
				return nil, err
			}
			a = append(a, v)
		}
		_, err := d.Token()
		return a, err
	default:
		return t, nil
	}
}

func compileSchema(raw []byte) (*schemaNode, error) {
	v, err := decodeToolJSON(raw)
	if err != nil {
		return nil, err
	}
	count := 0
	s, err := compileNode(v, 1, &count, false)
	if err != nil {
		return nil, err
	}
	if s.kind != "object" {
		return nil, fmt.Errorf("schema root must be an object")
	}
	return s, nil
}

func schemaNumber(v any) (*big.Rat, bool) {
	n, ok := v.(json.Number)
	if !ok || len(n) > 128 {
		return nil, false
	}
	// Bound exponent before allocating arbitrary precision integers.
	if i := strings.IndexAny(string(n), "eE"); i >= 0 {
		e, ok := new(big.Int).SetString(string(n)[i+1:], 10)
		if !ok || !e.IsInt64() || e.Int64() < -308 || e.Int64() > 308 {
			return nil, false
		}
	}
	return new(big.Rat).SetString(string(n))
}

func compileNode(v any, depth int, count *int, property bool) (*schemaNode, error) {
	m, ok := v.(map[string]any)
	if !ok || depth > maxSchemaDepth {
		return nil, fmt.Errorf("invalid schema node or depth")
	}
	s := &schemaNode{maxSize: maxSchemaBytes}
	s.kind, _ = m["type"].(string)
	allowed := map[string]bool{"type": true, "description": true, "enum": true}
	var keys []string
	switch s.kind {
	case "object":
		keys = []string{"properties", "required", "additionalProperties"}
	case "array":
		keys = []string{"items", "minItems", "maxItems", "uniqueItems"}
	case "string":
		keys = []string{"minLength", "maxLength", "pattern", "format"}
	case "integer", "number":
		keys = []string{"minimum", "maximum"}
	case "boolean":
	default:
		return nil, fmt.Errorf("unsupported schema type")
	}
	for _, k := range keys {
		allowed[k] = true
	}
	for k := range m {
		if !allowed[k] {
			return nil, fmt.Errorf("unsupported schema keyword %q", k)
		}
	}
	if _, exists := m["description"]; property && !exists {
		return nil, fmt.Errorf("missing property description")
	}
	if d, exists := m["description"]; exists {
		str, ok := d.(string)
		if !ok || strings.TrimSpace(str) == "" || utf8.RuneCountInString(str) > 512 {
			return nil, fmt.Errorf("invalid schema description")
		}
	}
	if e, exists := m["enum"]; exists {
		a, ok := e.([]any)
		if !ok || len(a) == 0 || len(a) > maxSchemaEnum || s.kind == "object" || s.kind == "array" {
			return nil, fmt.Errorf("invalid enum")
		}
		s.enum = a
	}
	size := func(key string, fallback int) (int, error) {
		v, exists := m[key]
		if !exists {
			return fallback, nil
		}
		n, ok := schemaNumber(v)
		if !ok || !n.IsInt() || n.Sign() < 0 || !n.Num().IsInt64() || n.Num().Int64() > maxSchemaBytes {
			return 0, fmt.Errorf("invalid size bound")
		}
		return int(n.Num().Int64()), nil
	}
	var err error
	switch s.kind {
	case "object":
		p, ok := m["properties"].(map[string]any)
		if !ok || m["additionalProperties"] != false {
			return nil, fmt.Errorf("objects must be closed")
		}
		s.properties = map[string]*schemaNode{}
		s.required = map[string]bool{}
		for k, child := range p {
			(*count)++
			if *count > maxSchemaProperties || !propertyNamePattern.MatchString(k) || normalizeName(k) == "" {
				return nil, fmt.Errorf("invalid property count or name")
			}
			if _, reserved := reservedPropertyNames[normalizeName(k)]; reserved {
				return nil, fmt.Errorf("reserved property name")
			}
			node, err := compileNode(child, depth+1, count, true)
			if err != nil {
				return nil, fmt.Errorf("property %q: %w", k, err)
			}
			s.properties[k] = node
		}
		if r, exists := m["required"]; exists {
			a, ok := r.([]any)
			if !ok {
				return nil, fmt.Errorf("invalid required")
			}
			for _, x := range a {
				k, ok := x.(string)
				if !ok || s.properties[k] == nil || s.required[k] {
					return nil, fmt.Errorf("invalid required property")
				}
				s.required[k] = true
			}
		}
	case "string", "array":
		lo, hi := "minLength", "maxLength"
		if s.kind == "array" {
			lo, hi = "minItems", "maxItems"
		}
		if _, exists := m[hi]; !exists && len(s.enum) == 0 {
			return nil, fmt.Errorf("missing upper size bound")
		}
		s.minSize, err = size(lo, 0)
		if err != nil {
			return nil, err
		}
		s.maxSize, err = size(hi, maxSchemaBytes)
		if err != nil {
			return nil, err
		}
		if s.minSize > s.maxSize {
			return nil, fmt.Errorf("inverted size bounds")
		}
		if s.kind == "array" {
			s.items, err = compileNode(m["items"], depth+1, count, false)
			if err != nil {
				return nil, err
			}
			if u, exists := m["uniqueItems"]; exists {
				s.uniqueItems, ok = u.(bool)
				if !ok {
					return nil, fmt.Errorf("uniqueItems must be boolean")
				}
			}
		} else {
			if p, exists := m["pattern"]; exists {
				str, ok := p.(string)
				if !ok || len(str) > 512 {
					return nil, fmt.Errorf("invalid pattern")
				}
				if _, err := regexp.Compile(str); err != nil {
					return nil, err
				}
				s.pattern, err = regexp.Compile(`\A(?:` + str + `)\z`)
				if err != nil {
					return nil, err
				}
			}
			if f, exists := m["format"]; exists {
				s.format, ok = f.(string)
				if !ok || s.format != "date-time" {
					return nil, fmt.Errorf("unsupported format")
				}
			}
		}
	case "number", "integer":
		for _, k := range []string{"minimum", "maximum"} {
			v, exists := m[k]
			if !exists && len(s.enum) > 0 {
				continue
			}
			n, ok := schemaNumber(v)
			if !ok {
				return nil, fmt.Errorf("missing or invalid numeric bound")
			}
			if k == "minimum" {
				s.min = n
			} else {
				s.max = n
			}
		}
		if s.min != nil && s.max != nil && s.min.Cmp(s.max) > 0 {
			return nil, fmt.Errorf("inverted numeric bounds")
		}
	}
	enums := s.enum
	s.enum = nil
	for _, e := range enums {
		if err := checkValue(s, e); err != nil {
			return nil, fmt.Errorf("invalid enum value: %w", err)
		}
	}
	if !uniqueValues(enums) {
		return nil, fmt.Errorf("duplicate enum value")
	}
	s.enum = enums

	return s, nil
}

func checkValue(s *schemaNode, v any) error {
	invalid := fmt.Errorf("argument violates schema")
	switch s.kind {
	case "object":
		m, ok := v.(map[string]any)
		if !ok {
			return invalid
		}
		for k := range s.required {
			if _, ok := m[k]; !ok {
				return invalid
			}
		}
		for k, x := range m {
			child := s.properties[k]
			if child == nil {
				return invalid
			}
			if err := checkValue(child, x); err != nil {
				return err
			}
		}
	case "array":
		a, ok := v.([]any)
		if !ok || len(a) < s.minSize || len(a) > s.maxSize {
			return invalid
		}
		for _, x := range a {
			if err := checkValue(s.items, x); err != nil {
				return err
			}
		}
		if s.uniqueItems && !uniqueValues(a) {
			return invalid
		}
	case "string":
		str, ok := v.(string)
		if !ok {
			return invalid
		}
		n := utf8.RuneCountInString(str)
		if n < s.minSize || n > s.maxSize {
			return invalid
		}
		if s.pattern != nil && !s.pattern.MatchString(str) {
			return invalid
		}
		if s.format == "date-time" {
			if !dateTimePattern.MatchString(str) {
				return invalid
			}
			if _, err := time.Parse(time.RFC3339Nano, str); err != nil {
				return invalid
			}
		}
	case "integer", "number":
		n, ok := schemaNumber(v)
		if !ok || (s.kind == "integer" && !n.IsInt()) {
			return invalid
		}
		if s.min != nil && n.Cmp(s.min) < 0 || s.max != nil && n.Cmp(s.max) > 0 {
			return invalid
		}
	case "boolean":
		if _, ok := v.(bool); !ok {
			return invalid
		}
	}
	if len(s.enum) > 0 {
		for _, e := range s.enum {
			if s.kind == "number" || s.kind == "integer" {
				a, _ := schemaNumber(v)
				b, _ := schemaNumber(e)
				if a != nil && b != nil && a.Cmp(b) == 0 {
					return nil
				}
			} else if v == e {
				return nil
			}
		}
		return invalid
	}
	return nil
}

// uniqueValues compares JSON values structurally, with exact numeric equality.
// Type tags prevent collisions between strings and normalized numbers.
func uniqueValues(values []any) bool {
	seen := make(map[string]struct{}, len(values))
	for _, v := range values {
		key, err := json.Marshal(normalizeEquality(v))
		if err != nil {
			return false
		}
		if _, exists := seen[string(key)]; exists {
			return false
		}
		seen[string(key)] = struct{}{}
	}
	return true
}

func normalizeEquality(v any) any {
	switch x := v.(type) {
	case json.Number:
		n, ok := schemaNumber(x)
		if !ok {
			return []any{"invalid-number", string(x)}
		}
		return []any{"number", n.RatString()}
	case string:
		return []any{"string", x}
	case bool:
		return []any{"boolean", x}
	case []any:
		a := make([]any, len(x))
		for i, item := range x {
			a[i] = normalizeEquality(item)
		}
		return []any{"array", a}
	case map[string]any:
		m := make(map[string]any, len(x))
		for k, item := range x {
			m[k] = normalizeEquality(item)
		}
		return []any{"object", m}
	default:
		return []any{"null"}
	}
}

// Check the wire syntax before time.Parse validates the calendar date.
var dateTimePattern = regexp.MustCompile(
	`\A[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(?:\.[0-9]+)?(?:Z|[+-](?:[01][0-9]|2[0-3]):[0-5][0-9])\z`,
)

var propertyNamePattern = regexp.MustCompile(`\A[A-Za-z_][A-Za-z0-9_-]{0,63}\z`)

var reservedPropertyNames = func() map[string]struct{} {
	names := []string{
		"organization_id", "org_id", "tenant_id",
		"call_id", "session_id", "agent_id", "conversation_id",
		"task_id", "invocation_id", "idempotency_key",
		"token", "scope", "principal", "subject",
		"collection", "collection_id", "knowledge_id", "document_id",
		"credential_ref", "authorization", "api_key", "access_token",
		"phone_number", "sip_uri", "transfer_to", "destination",
		"recipient", "to", "email", "email_to", "reply_to", "phone", "msisdn",
		"url", "endpoint", "host", "webhook_url", "callback_url",
	}
	reserved := make(map[string]struct{}, len(names))
	for _, name := range names {
		reserved[normalizeName(name)] = struct{}{}
	}
	return reserved
}()

func normalizeName(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}
