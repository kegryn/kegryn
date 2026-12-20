package listquery

import (
	"slices"

	"github.com/kegryn/kegryn/server/pkg/apperror"
)

func (p *Parser) sortKey(fields []string) (string, error) {
	field := fields[0]
	if v := p.Text("sort"); v != nil {
		field = *v
	}
	order := "desc"
	if v := p.Text("order"); v != nil {
		order = *v
	}
	if p.Err != nil {
		return "", p.Err
	}
	if !slices.Contains(fields, field) {
		return "", apperror.NewBadRequest("unsupported sort field")
	}
	if order != "asc" && order != "desc" {
		return "", apperror.NewBadRequest("order must be asc or desc")
	}
	return field + ":" + order, nil
}
