package organization

import (
	"strings"

	"github.com/kegryn/kegryn/server/internal/identity/users"
	"github.com/kegryn/kegryn/server/pkg/apperror"
)

func normalizeEmail(value *string) (*string, error) {
	if value == nil {
		return nil, nil
	}
	address, err := users.Normalize(*value)
	if err != nil {
		return nil, apperror.NewBadRequest("invalid organization email")
	}
	return &address, nil
}

func normalizeName(value string) (string, error) {
	name := strings.TrimSpace(value)
	if name == "" {
		return "", apperror.NewBadRequest("name is required")
	}
	if strings.ContainsAny(name, "\r\n\x00") {
		return "", apperror.NewBadRequest("invalid name")
	}
	return name, nil
}
