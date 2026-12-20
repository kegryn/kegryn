package placement

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	pb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
	integration "github.com/kegryn/kegryn/server/internal/integrations/runtime"
)

var ErrNoWorker = errors.New("no runtime worker available")

var ErrOwnerUnavailable = errors.New("runtime session owner unavailable")

type Worker interface {
	Endpoint() string
	GetStatus(context.Context) (integration.Status, error)
	StartSession(context.Context, *pb.StartSessionRequest) (*pb.StartSessionResponse, error)
	StopSession(context.Context, *pb.StopSessionRequest) (*pb.StopSessionResponse, error)
}

type workerState struct {
	client  Worker
	status  integration.Status
	id      uuid.UUID
	checked time.Time
}

func (w workerState) ready(now time.Time) bool {
	return now.Sub(w.checked) < statusTTL && w.status.Ready() && w.status.MaxSessions > 0
}
