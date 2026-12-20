package members

import (
	"net/url"
	"strings"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/pkg/apperror"
	"github.com/kegryn/kegryn/server/pkg/listquery"
)

const (
	roleOwner  = "owner"
	roleAdmin  = "admin"
	roleMember = "member"
)

func validateOrganizationID(id uuid.UUID) error {
	if id == uuid.Nil {
		return apperror.NewBadRequest("organization_id is required")
	}

	return nil
}

func validateUserID(id uuid.UUID, field string) error {
	if id == uuid.Nil {
		return apperror.NewBadRequest(field + " is required")
	}

	return nil
}

func normalizeRole(role string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(role))
	if normalized == "" {
		normalized = roleMember
	}

	if normalized != roleOwner && normalized != roleAdmin && normalized != roleMember {
		return "", apperror.NewBadRequest("role must be owner, admin, or member")
	}

	return normalized, nil
}

func parseFilters(values url.Values) (ListRequest, error) {
	page, err := listquery.ParsePage(values, []string{"created_at", "role", "updated_at"}, "role")
	if err != nil {
		return ListRequest{}, err
	}
	p := listquery.Parser{Values: values}
	req := ListRequest{
		Page: page,
		Role: p.Text("role"),
	}
	if err := listquery.Enum("role", req.Role, "owner", "admin", "member"); err != nil {
		return ListRequest{}, err
	}
	return req, p.Err
}
