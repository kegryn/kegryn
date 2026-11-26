package tenant

import (
	"net/mail"
	"strings"
)

func ValidateCreate(input CreateInput) error {
	if strings.TrimSpace(input.Name) == "" {
		return ErrNameRequired
	}
	if len(input.Name) > 120 {
		return ErrInvalidName
	}
	if strings.TrimSpace(input.Email) == "" {
		return ErrEmailRequired
	}
	if err := validateEmail(input.Email); err != nil {
		return err
	}
	return nil
}

func ValidateUpdate(input UpdateInput) error {
	if input.Name == nil && input.Email == nil {
		return ErrInvalidInput
	}
	if input.Name != nil {
		if strings.TrimSpace(*input.Name) == "" {
			return ErrNameRequired
		}
		if len(*input.Name) > 120 {
			return ErrInvalidName
		}
	}
	if input.Email != nil {
		if strings.TrimSpace(*input.Email) == "" {
			return ErrEmailRequired
		}
		if err := validateEmail(*input.Email); err != nil {
			return err
		}
	}
	return nil
}

func validateEmail(value string) error {
	address, err := mail.ParseAddress(value)
	if err != nil || address.Address != value {
		return ErrInvalidEmail
	}
	return nil
}
