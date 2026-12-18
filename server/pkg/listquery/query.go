// Package listquery parses optional organization list query parameters.
package listquery

import (
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/pkg/apperror"
)

// Parser records the first invalid parameter while parsing a typed request.
type Parser struct {
	Values url.Values
	Err    error
}

func (p *Parser) invalid(key, reason string) {
	if p.Err == nil {
		p.Err = apperror.NewBadRequest(key + " " + reason)
	}
}

func (p *Parser) Text(key string) *string {
	values, ok := p.Values[key]
	if !ok {
		return nil
	}
	if len(values) != 1 {
		p.invalid(key, "must be supplied once")
		return nil
	}
	value := strings.TrimSpace(values[0])
	if value == "" {
		p.invalid(key, "must not be empty")
		return nil
	}
	return &value
}

func (p *Parser) UUID(key string) *uuid.UUID {
	value := p.Text(key)
	if value == nil {
		return nil
	}
	id, err := uuid.Parse(*value)
	if err != nil || id == uuid.Nil {
		p.invalid(key, "must be a non-zero UUID")
		return nil
	}
	return &id
}

func (p *Parser) Bool(key string) *bool {
	value := p.Text(key)
	if value == nil {
		return nil
	}
	if *value != "true" && *value != "false" {
		p.invalid(key, "must be true or false")
		return nil
	}
	result := *value == "true"
	return &result
}

func (p *Parser) Time(key string) *time.Time {
	value := p.Text(key)
	if value == nil {
		return nil
	}
	result, err := time.Parse(time.RFC3339Nano, *value)
	if err != nil || result.IsZero() {
		p.invalid(key, "must be an RFC3339 timestamp")
		return nil
	}
	result = result.UTC()
	return &result
}

func Enum(key string, value *string, allowed ...string) error {
	if value == nil {
		return nil
	}
	for _, candidate := range allowed {
		if *value == candidate {
			return nil
		}
	}
	return apperror.NewBadRequest("invalid " + key)
}

func ID(key string, value *uuid.UUID) error {
	if value != nil && *value == uuid.Nil {
		return apperror.NewBadRequest("invalid " + key)
	}
	return nil
}

// Range validates a half-open interval [from, before).
func Range(from, before *time.Time) error {
	if from != nil && from.IsZero() || before != nil && before.IsZero() {
		return apperror.NewBadRequest("date bounds must not be zero")
	}
	if from != nil && before != nil && !from.Before(*before) {
		return apperror.NewBadRequest("date range start must precede end")
	}
	return nil
}

// Page describes an offset-based page with optional half-open time bounds.
type Page struct {
	Limit  int32
	Offset int32
	From   *time.Time
	To     *time.Time
}

func ParsePage(values url.Values) (Page, error) {
	page := Page{Limit: 50}
	if values.Has("limit") {
		n, err := strconv.ParseInt(values.Get("limit"), 10, 32)
		if err != nil || n < 1 || n > 100 {
			return Page{}, apperror.NewBadRequest("limit must be between 1 and 100")
		}
		page.Limit = int32(n)
	}
	if values.Has("offset") {
		n, err := strconv.ParseInt(values.Get("offset"), 10, 32)
		if err != nil || n < 0 {
			return Page{}, apperror.NewBadRequest("invalid offset")
		}
		page.Offset = int32(n)
	}
	p := Parser{Values: values}
	page.From, page.To = p.Time("from"), p.Time("to")
	if p.Err != nil {
		return Page{}, p.Err
	}
	if err := Range(page.From, page.To); err != nil {
		return Page{}, apperror.NewBadRequest("from must precede to")
	}
	return page, nil
}

// PageData omits the extra row fetched to detect a following page.
func PageData[T any](key string, rows []T, limit, offset int32) map[string]any {
	return map[string]any{
		key:        rows[:min(len(rows), int(limit))],
		"limit":    limit,
		"offset":   offset,
		"has_more": len(rows) > int(limit),
	}
}
