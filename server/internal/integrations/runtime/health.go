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
	ActiveSessions        uint32
	PendingSessions       uint32
	MaxSessions           uint32
	CPUPercent            uint32
	AdmissionPaused       bool
	Draining              bool
	InstanceID            string
	RuntimeConfigured     bool
	MediaBridgeConfigured bool
	ControlPlaneConnected bool
	ProtocolVersion       runtimepb.ProtocolVersion
}

// Ready reports whether the worker can accept new sessions.
func (s Status) Ready() bool {
	id, err := uuid.Parse(s.InstanceID)
	return err == nil && id != uuid.Nil && !s.Draining &&
		s.ProtocolVersion == runtimepb.ProtocolVersion_PROTOCOL_VERSION_V1 &&
		s.RuntimeConfigured && s.MediaBridgeConfigured && s.ControlPlaneConnected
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
		ActiveSessions:        response.GetActiveSessions(),
		PendingSessions:       response.GetPendingSessions(),
		MaxSessions:           response.GetMaxSessions(),
		CPUPercent:            response.GetCpuPercent(),
		AdmissionPaused:       response.GetAdmissionPaused(),
		Draining:              response.GetDraining(),
		InstanceID:            response.GetInstanceId(),
		RuntimeConfigured:     response.GetRuntimeConfigured(),
		MediaBridgeConfigured: response.GetMediaBridgeConfigured(),
		ControlPlaneConnected: response.GetControlPlaneConnected(),
		ProtocolVersion:       response.GetProtocolVersion(),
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
		return fmt.Errorf("runtime is not ready for new sessions")
	}
	return nil
}
