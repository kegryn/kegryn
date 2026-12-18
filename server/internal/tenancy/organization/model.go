package organization

import (
	"time"

	"github.com/google/uuid"
)

type Response struct {
	Email     string    `json:"email"`
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Status    string    `json:"status"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type CreateRequest struct {
	Email *string `json:"email,omitempty"`
	Name  string  `json:"name"`
}

type TransferRequest struct {
	UserID uuid.UUID `json:"user_id"`
}

type UpdateRequest struct {
	Email *string `json:"email,omitempty"`
	Name  *string `json:"name,omitempty"`
}
