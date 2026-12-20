package members

import (
	"time"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/pkg/listquery"
)

type Response struct {
	UserID    uuid.UUID `json:"user_id"`
	Role      string    `json:"role"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type CreateRequest struct {
	UserID uuid.UUID `json:"user_id"`
	Role   string    `json:"role"`
}

type UpdateRequest struct {
	Role string `json:"role"`
}

type ListRequest struct {
	listquery.Page
	Role *string
}
