package credentials

import (
	"strings"
	"unicode/utf8"
)

func validatePassword(password string) error {
	if utf8.RuneCountInString(strings.TrimSpace(password)) < 12 || len(password) > 256 {
		return ErrPasswordLength
	}
	return nil
}
