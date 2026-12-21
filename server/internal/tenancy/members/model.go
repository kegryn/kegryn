package members

import (
	"time"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/pkg/listquery"
)

type Member struct {
	UserID    uuid.UUID `json:"user_id"    format:"uuid"`
	Role      string    `json:"role"                     enum:"owner,admin,member"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type AddMember struct {
	UserID uuid.UUID `json:"user_id"        format:"uuid"`
	Role   string    `json:"role,omitempty"               enum:"admin,member"`
}

type UpdateMemberRole struct {
	Role string `json:"role" enum:"admin,member"`
}

type ListRequest struct {
	listquery.Page
	Role *string
}
