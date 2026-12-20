package listquery

import (
	"net/url"
	"slices"
	"strconv"

	"github.com/kegryn/kegryn/server/pkg/apperror"
)

// ParsePage uses the first sort field as the resource default.
func ParsePage(values url.Values, fields []string, filters ...string) (Page, error) {
	for key, raw := range values {
		switch key {
		case "limit", "offset", "from", "to", "sort", "order":
		default:
			if !slices.Contains(filters, key) {
				return Page{}, apperror.NewBadRequest("unsupported query parameter")
			}
		}
		if len(raw) != 1 {
			return Page{}, apperror.NewBadRequest(key + " must be supplied once")
		}
	}
	if len(fields) == 0 {
		return Page{}, apperror.NewBadRequest("missing sort fields")
	}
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

	page.Search = p.Text("search")
	if page.Search != nil && len(*page.Search) > 128 {
		return Page{}, apperror.NewBadRequest("search exceeds 128 bytes")
	}
	key, err := p.sortKey(fields)
	if err != nil {
		return Page{}, err
	}
	page.SortKey = key
	return page, nil
}

func Collection[T any](rows []T, limit, offset int32) Result[T] {
	if rows == nil {
		rows = []T{}
	}
	return Result[T]{
		Success: true,
		Data:    rows[:min(len(rows), int(limit))],
		Pagination: Pagination{
			Limit:   limit,
			Offset:  offset,
			HasMore: len(rows) > int(limit),
		},
	}
}
