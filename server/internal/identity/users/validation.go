package users

import (
	"errors"
	"net/mail"
	"strings"
)

func Normalize(value string) (string, error) {
	value = strings.TrimSpace(value)
	if len(value) == 0 || len(value) > 254 {
		return "", errors.New("invalid email")
	}
	address, err := mail.ParseAddress(value)
	if err != nil || address.Name != "" || address.Address != value {
		return "", errors.New("invalid email")
	}
	// Match the existing PostgreSQL CITEXT account lookup semantics.
	return strings.ToLower(value), nil
}
