package listquery

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
)

const (
	DefaultLimit = 20
	MaxLimit     = 100
)

var ErrInvalidQuery = errors.New("listquery: invalid list query")

type Order string

const (
	OrderAscending  Order = "asc"
	OrderDescending Order = "desc"
)

// Query contains transport-level pagination and ordering parameters.
// Sort is an application-defined field name and must be allow-listed by its consumer.
type Query struct {
	Limit  int
	Offset int
	Sort   string
	Order  Order
}

func Parse(values url.Values) (Query, error) {
	query := Query{
		Limit: DefaultLimit,
		Order: OrderAscending,
	}

	if raw := values.Get("limit"); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > MaxLimit {
			return Query{}, ErrInvalidQuery
		}
		query.Limit = limit
	}

	if raw := values.Get("offset"); raw != "" {
		offset, err := strconv.Atoi(raw)
		if err != nil || offset < 0 {
			return Query{}, ErrInvalidQuery
		}
		query.Offset = offset
	}

	query.Sort = strings.TrimSpace(values.Get("sort"))
	if raw := values.Get("order"); raw != "" {
		order := Order(strings.ToLower(strings.TrimSpace(raw)))
		if order != OrderAscending && order != OrderDescending {
			return Query{}, ErrInvalidQuery
		}
		query.Order = order
	}

	return query, nil
}
