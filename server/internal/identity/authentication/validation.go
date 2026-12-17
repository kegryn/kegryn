package authentication

import (
	"net/mail"
	"strings"
)

func validateEmail(value string) (string, error) {
	value = strings.TrimSpace(value)
	if len(value) == 0 || len(value) > 254 {
		return "", ErrInvalidIdentifier
	}
	address, err := mail.ParseAddress(value)
	if err != nil || address.Name != "" || address.Address != value {
		return "", ErrInvalidIdentifier
	}
	// Match the existing PostgreSQL CITEXT account lookup semantics.
	return strings.ToLower(value), nil
}
