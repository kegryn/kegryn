package carriers

import (
	"time"

	"github.com/google/uuid"
)

type CreateCarrier struct {
	Name string `json:"name"`
}

type UpdateCarrier struct {
	Name string `json:"name"`
}

type CarrierResponse struct {
	ID             uuid.UUID `json:"id"              format:"uuid"`
	OrganizationID uuid.UUID `json:"organization_id" format:"uuid"`
	Name           string    `json:"name"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}
