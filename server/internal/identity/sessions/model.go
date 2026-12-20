package sessions

import (
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/pkg/listquery"
)

const Cookie = "__Host-kegryn"

const Lifetime = 30 * 24 * time.Hour

var ErrInvalidSession = errors.New("invalid user session")

type Current struct {
	UserID    uuid.UUID
	SessionID uuid.UUID
	Token     string `json:"-"`
}

type ListRequest struct {
	listquery.Page
	AuthenticationMethod *string
}
