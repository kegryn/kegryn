package runtime

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	runtimepb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

const serviceName = "kegryn.runtime.RuntimeService"

type Status struct {
	Available             uint32
	InstanceID            string
	RuntimeConfigured     bool
	MediaBridgeConfigured bool
}

// Ready describes execution capability. Capacity only governs new admissions.
func (s Status) Ready() bool {
	id, err := uuid.Parse(s.InstanceID)
	return err == nil && id != uuid.Nil && s.RuntimeConfigured && s.MediaBridgeConfigured
}

// GetStatus reports capabilities even when the runtime is not ready.
func (c *Client) GetStatus(ctx context.Context) (Status, error) {
	ctx, cancel, err := c.requestContext(ctx)
	if err != nil {
		return Status{}, err
	}
	defer cancel()

	response, err := c.rpc.GetRuntimeStatus(ctx, &runtimepb.GetRuntimeStatusRequest{})
	if err != nil {
		return Status{}, fmt.Errorf("get runtime status: %w", err)
	}
	return Status{
		Available:             response.GetAvailableSessions(),
		InstanceID:            response.GetInstanceId(),
		RuntimeConfigured:     response.GetRuntimeConfigured(),
		MediaBridgeConfigured: response.GetMediaBridgeConfigured(),
	}, nil
}

// HealthCheck requires both the named gRPC service and voice execution to be ready.
func (c *Client) HealthCheck(ctx context.Context) error {
	ctx, cancel, err := c.requestContext(ctx)
	if err != nil {
		return err
	}
	defer cancel()

	response, err := c.health.Check(ctx, &healthpb.HealthCheckRequest{Service: serviceName})
	if err != nil {
		return fmt.Errorf("check runtime health: %w", err)
	}
	if response.GetStatus() != healthpb.HealthCheckResponse_SERVING {
		return fmt.Errorf("runtime service is not serving: %s", response.GetStatus())
	}
	status, err := c.GetStatus(ctx)
	if err != nil {
		return err
	}
	if !status.Ready() {
		return fmt.Errorf("runtime voice execution is not configured")
	}
	return nil
}
