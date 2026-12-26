package sessions

import (
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
	"github.com/kegryn/kegryn/server/pkg/listquery"
)

const Cookie = httpapi.SessionCookie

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

type Session struct {
	ID                   string    `json:"id"                    format:"uuid"`
	UserID               string    `json:"user_id"               format:"uuid"`
	AuthenticationMethod string    `json:"authentication_method"               enum:"password,email_otp"`
	IPAddress            *string   `json:"ip_address"`
	UserAgent            *string   `json:"user_agent"`
	AuthenticatedAt      time.Time `json:"authenticated_at"`
	LastSeenAt           time.Time `json:"last_seen_at"`
	ExpiresAt            time.Time `json:"expires_at"`
	CreatedAt            time.Time `json:"created_at"`
}

type SessionPage struct {
	Success    bool                 `json:"success"    enum:"true"`
	Data       []Session            `json:"data"                   nullable:"false"`
	Pagination listquery.Pagination `json:"pagination"`
}
