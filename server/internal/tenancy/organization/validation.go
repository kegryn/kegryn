package organization

import (
	"strings"

	"github.com/kegryn/kegryn/server/internal/identity/users"
	"github.com/kegryn/kegryn/server/pkg/apperror"
)

func normalizeEmail(value **string) error {
	if *value == nil {
		return nil
	}
	address, err := users.Normalize(**value)
	if err != nil {
		return apperror.NewBadRequest("invalid organization email")
	}
	*value = &address
	return nil
}

func normalizeRequiredString(value string, field string) (string, error) {
	normalized := strings.TrimSpace(value)
	if strings.ContainsAny(normalized, "\r\n\x00") {
		return "", apperror.NewBadRequest("invalid " + field)
	}
	if normalized == "" {
		return "", apperror.NewBadRequest(field + " is required")
	}

	return normalized, nil
}
