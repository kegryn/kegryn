package api_keys

import (
	"strings"
	"time"
)

func ValidateCreate(input CreateInput, now time.Time) error {
	if strings.TrimSpace(input.Name) == "" || len(strings.TrimSpace(input.Name)) > 100 {
		return ErrInvalidName
	}
	if input.ExpiresAt != nil && !input.ExpiresAt.After(now) {
		return ErrInvalidExpiry
	}
	return nil
}
