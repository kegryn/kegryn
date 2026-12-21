package invitations

import (
	"net/mail"
	"net/url"
	"strings"

	"github.com/kegryn/kegryn/server/pkg/apperror"
	"github.com/kegryn/kegryn/server/pkg/listquery"
)

func validateCreate(req CreateInvitation) (CreateInvitation, error) {
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	address, err := mail.ParseAddress(req.Email)
	if err != nil || address.Address != req.Email {
		return req, apperror.NewBadRequest("invalid email")
	}
	req.Role = strings.TrimSpace(req.Role)
	if req.Role == "" {
		req.Role = "member"
	}
	if req.Role != "member" && req.Role != "admin" {
		return req, apperror.NewBadRequest("role must be member or admin")
	}
	return req, nil
}

func parseFilters(values url.Values) (ListRequest, error) {
	page, err := listquery.ParsePage(
		values,
		[]string{"created_at", "role", "email", "expires_at"},
		"role",
		"search",
	)
	if err != nil {
		return ListRequest{}, err
	}
	p := listquery.Parser{Values: values}
	req := ListRequest{
		Page: page,
		Role: p.Text("role"),
	}
	if err := listquery.Enum("role", req.Role, "admin", "member"); err != nil {
		return ListRequest{}, err
	}
	return req, p.Err
}
