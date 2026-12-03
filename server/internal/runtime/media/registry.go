package media

import (
	"context"
	"sync/atomic"
	"time"

	valkeyintegration "github.com/leamout/leamout/server/internal/integrations/valkey"
	"github.com/leamout/leamout/server/internal/media/session"
	"github.com/leamout/leamout/server/internal/observability/logging"
	"github.com/leamout/leamout/server/internal/runtime/medianodes"
)

const mediaNodeHeartbeatInterval = 5 * time.Second

type nodeRegistration struct {
	redis    *valkeyintegration.Client
	registry *medianodes.Registry
	cancel   context.CancelFunc
	done     chan struct{}
	nodeID   string
	draining atomic.Bool
}

func startNodeRegistration(
	ctx context.Context,
	cfg Config,
	manager *session.Manager,
	logger *logging.Logger,
) (*nodeRegistration, error) {
	if cfg.ValkeyAddress == "" {
		return nil, nil
	}

	client, err := valkeyintegration.New(
		ctx,
		valkeyintegration.DefaultConfig(cfg.ValkeyAddress),
	)
	if err != nil {
		return nil, err
	}

	registry := medianodes.NewRegistry(client)
	registrationCtx, cancel := context.WithCancel(context.Background())
	registration := &nodeRegistration{
		redis:    client,
		registry: registry,
		cancel:   cancel,
		done:     make(chan struct{}),
		nodeID:   cfg.NodeID,
	}

	heartbeat := func() {
		draining := registration.draining.Load()
		err := registry.Heartbeat(registrationCtx, medianodes.Node{
			ID:         cfg.NodeID,
			ControlURL: cfg.ControlURL,
			AudioURL:   cfg.PublicWebSocket,
			Capacity:   cfg.MaxSessions,
			Active:     manager.Active(),
			Draining:   draining,
		})
		if err != nil && logger != nil {
			logger.Warn(
				context.Background(),
				"heartbeat media node",
				"node_id", cfg.NodeID,
				"error", err,
			)
		}
		for _, sessionID := range manager.SessionIDs() {
			_ = registry.Refresh(registrationCtx, cfg.NodeID, sessionID)
		}
	}

	heartbeat()
	go func() {
		defer close(registration.done)
		ticker := time.NewTicker(mediaNodeHeartbeatInterval)
		defer ticker.Stop()
		for {
			select {
			case <-registrationCtx.Done():
				return
			case <-ticker.C:
				heartbeat()
			}
		}
	}()

	return registration, nil
}

func (r *nodeRegistration) beginDrain(
	ctx context.Context,
	cfg Config,
	manager *session.Manager,
) {
	if r == nil {
		return
	}
	r.draining.Store(true)
	_ = r.registry.Heartbeat(ctx, medianodes.Node{
		ID:         cfg.NodeID,
		ControlURL: cfg.ControlURL,
		AudioURL:   cfg.PublicWebSocket,
		Capacity:   cfg.MaxSessions,
		Active:     manager.Active(),
		Draining:   true,
	})
}

func (r *nodeRegistration) close(ctx context.Context) {
	if r == nil {
		return
	}
	r.cancel()
	<-r.done
	_ = r.registry.RemoveNode(ctx, r.nodeID)
	_ = r.redis.Close()
}
