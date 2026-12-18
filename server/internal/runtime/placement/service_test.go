package placement

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
	pb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
	integration "github.com/kegryn/kegryn/server/internal/integrations/runtime"
)

type probe struct {
	Worker
	integration.Status
}

func (p *probe) GetStatus(context.Context) (integration.Status, error) { return p.Status, nil }

func TestCandidates(t *testing.T) {
	id := uuid.New()
	ready := integration.Status{
		InstanceID:            id.String(),
		RuntimeConfigured:     true,
		MediaBridgeConfigured: true,
		ControlPlaneConnected: true,
		ProtocolVersion:       pb.ProtocolVersion_PROTOCOL_VERSION_V1,
	}
	for _, test := range []struct {
		name   string
		change func(*integration.Status)
		want   int
	}{
		{"ready", func(*integration.Status) {}, 1},
		{"missing runtime", func(s *integration.Status) { s.RuntimeConfigured = false }, 0},
		{"missing media", func(s *integration.Status) { s.MediaBridgeConfigured = false }, 0},
		{"control disconnected", func(s *integration.Status) { s.ControlPlaneConnected = false }, 0},
		{"missing protocol", func(s *integration.Status) { s.ProtocolVersion = 0 }, 0},
		{"unknown protocol", func(s *integration.Status) { s.ProtocolVersion = 99 }, 0},
		{"draining", func(s *integration.Status) { s.Draining = true }, 0},
		{"invalid boot", func(s *integration.Status) { s.InstanceID = "invalid" }, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			p := &probe{Status: ready}
			test.change(&p.Status)
			service := NewService([]*probe{p, p})
			count := 0
			for range service.Candidates(t.Context(), nil) {
				count++
			}
			if count != test.want {
				t.Fatalf("got %d candidates, want %d", count, test.want)
			}
		})
	}
}

func TestOwnerSurvivesDrainButNotRestart(t *testing.T) {
	id := uuid.New()
	p := &probe{Status: integration.Status{InstanceID: id.String(), Draining: true}}
	service := NewService([]*probe{p})
	if _, err := service.Owner(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	p.InstanceID = uuid.NewString()
	if _, err := service.Owner(t.Context(), id); !errors.Is(err, ErrOwnerUnavailable) {
		t.Fatal(err)
	}
}

func TestConcurrentRotation(t *testing.T) {
	workers := make([]*probe, 4)
	for i := range workers {
		workers[i] = &probe{Status: integration.Status{
			InstanceID: uuid.NewString(), RuntimeConfigured: true, MediaBridgeConfigured: true,
			ControlPlaneConnected: true,
			ProtocolVersion:       pb.ProtocolVersion_PROTOCOL_VERSION_V1,
		}}
	}
	service := NewService(workers)
	var wg sync.WaitGroup
	results := make(chan uuid.UUID, 100)
	for range cap(results) {
		wg.Go(func() {
			for _, id := range service.Candidates(t.Context(), nil) {
				results <- id
				break
			}
		})
	}
	wg.Wait()
	close(results)
	counts := map[uuid.UUID]int{}
	for id := range results {
		counts[id]++
	}
	for _, w := range workers {
		if got := counts[uuid.MustParse(w.InstanceID)]; got != 25 {
			t.Fatalf("worker got %d selections", got)
		}
	}
}
