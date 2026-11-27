package uuid

import (
	"errors"

	googleuuid "github.com/google/uuid"
)

// UUID is the UUID type used throughout Kegryn.
type UUID = googleuuid.UUID

var ErrNilUUID = errors.New("uuid: nil UUID is not allowed")

// New returns a newly generated random UUID.
func New() UUID {
	return googleuuid.New()
}

// Parse parses a UUID string.
func Parse(value string) (UUID, error) {
	return googleuuid.Parse(value)
}

// ParseNonNil parses a UUID string and rejects the nil UUID.
func ParseNonNil(value string) (UUID, error) {
	id, err := Parse(value)
	if err != nil {
		return googleuuid.Nil, err
	}
	if id == googleuuid.Nil {
		return googleuuid.Nil, ErrNilUUID
	}

	return id, nil
}

// IsNil reports whether id is the nil UUID.
func IsNil(id UUID) bool {
	return id == googleuuid.Nil
}
