package admission

import (
	"errors"

	"github.com/google/uuid"
)

var ErrLimit = errors.New("concurrent call limit reached")

type Request struct {
	OrganizationID, CallID uuid.UUID
	Seconds                int64
}
