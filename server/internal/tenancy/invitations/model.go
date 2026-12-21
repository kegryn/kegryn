package invitations

import (
	"time"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/pkg/listquery"
)

type CreateInvitation struct {
	Email string `json:"email"`
	Role  string `json:"role,omitempty" enum:"admin,member"`
}

type AcceptInvitation struct {
	Token string `json:"token" writeOnly:"true"`
}

type Invitation struct {
	ID        uuid.UUID `json:"id"         format:"uuid"`
	Email     string    `json:"email"`
	Role      string    `json:"role"                     enum:"admin,member"`
	Status    string    `json:"status"`
	ExpiresAt time.Time `json:"expires_at"`
}

type ListRequest struct {
	listquery.Page
	Role *string
}
