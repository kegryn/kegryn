package users

import (
	"net/mail"
	"strings"
)

func Normalize(value string) (string, error) {
	value = strings.TrimSpace(value)
	if len(value) == 0 || len(value) > 254 {
		return "", ErrInvalidEmail
	}
	address, err := mail.ParseAddress(value)
	if err != nil || address.Name != "" || address.Address != value {
		return "", ErrInvalidEmail
	}
	// Match the existing PostgreSQL CITEXT account lookup semantics.
	return strings.ToLower(value), nil
}

func name(value string) (*string, error) {
	value = strings.TrimSpace(value)
	if len(value) > 128 || strings.ContainsAny(value, "\r\n\x00") {
		return nil, ErrInvalidName
	}
	if value == "" {
		return nil, nil
	}
	return &value, nil
}
