package knowledge

import (
	"bytes"
	"fmt"
	"mime"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/pkg/apperror"
)

func normalizeName(name string, limit int) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > limit || strings.ContainsRune(name, 0) {
		return "", apperror.NewBadRequest(fmt.Sprintf("name must contain 1 to %d characters", limit))
	}
	return name, nil
}

func validatePDF(data []byte) error {
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		return apperror.NewBadRequest("body must be a PDF document")
	}
	return nil
}

func validatePDFContentType(value string) error {
	contentType, _, err := mime.ParseMediaType(value)
	if err != nil || contentType != "application/pdf" {
		return apperror.NewBadRequest("content type must be application/pdf")
	}
	return nil
}

func parseRouteID(value, field string) (uuid.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil || id == uuid.Nil {
		return uuid.Nil, apperror.NewBadRequest("invalid " + field)
	}
	return id, nil
}
