package sessions

import (
	"net/url"

	"github.com/kegryn/kegryn/server/pkg/listquery"
)

func parseFilters(values url.Values) (ListRequest, error) {
	page, err := listquery.ParsePage(
		values,
		[]string{"last_seen_at", "created_at", "expires_at", "authenticated_at"},
		"authentication_method",
	)
	if err != nil {
		return ListRequest{}, err
	}
	p := listquery.Parser{Values: values}
	req := ListRequest{
		Page:                 page,
		AuthenticationMethod: p.Text("authentication_method"),
	}
	if err := listquery.Enum(
		"authentication_method",
		req.AuthenticationMethod,
		"password",
		"email_otp",
	); err != nil {
		return ListRequest{}, err
	}
	return req, p.Err
}
