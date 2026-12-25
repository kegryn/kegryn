package carriers

import (
	"strings"

	"github.com/kegryn/kegryn/server/pkg/apperror"
)

func normalizeName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", apperror.NewBadRequest("name is required")
	}
	return name, nil
}
