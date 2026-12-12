package placement

import (
	"errors"

	"github.com/google/uuid"
)

var ErrNoCapacity = errors.New("no runtime capacity available")

type Lease struct {
	InstanceID uuid.UUID
	SessionID  uuid.UUID
	Generation int64
}
