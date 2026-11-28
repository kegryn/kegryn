package invitations

import (
	"net/mail"
	"strings"
)

func ValidateCreate(input CreateInput) error {
	if input.Email == "" {
		return ErrInvalidEmail
	}
	if _, err := mail.ParseAddress(input.Email); err != nil {
		return ErrInvalidEmail
	}

	switch input.Role {
	case "", RoleMember, RoleAdmin:
		return nil
	default:
		return ErrInvalidRole
	}
}

func NormalizeCreate(input CreateInput) CreateInput {
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	input.Role = Role(strings.TrimSpace(string(input.Role)))
	if input.Role == "" {
		input.Role = RoleMember
	}
	return input
}

func ValidateAccept(input AcceptInput) error {
	if strings.TrimSpace(input.Token) == "" {
		return ErrInvalidInput
	}
	return nil
}
