package sessions

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

const Cookie = "__Host-kegryn"
const Lifetime = 30 * 24 * time.Hour

var ErrInvalidSession = errors.New("invalid user session")

type Current struct {
	UserID    uuid.UUID
	SessionID uuid.UUID
	Token     string `json:"-"`
}

type RevokeInput struct {
	ID uuid.UUID `json:"id"`
}
