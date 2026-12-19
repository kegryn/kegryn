package placement

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	pb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
	integration "github.com/kegryn/kegryn/server/internal/integrations/runtime"
)

type probe struct {
	Worker
	integration.Status
}

func (p *probe) GetStatus(context.Context) (integration.Status, error) { return p.Status, nil }

func readyWorker(capacity, active uint32) *probe {
	return &probe{Status: integration.Status{
		InstanceID:            uuid.NewString(),
		RuntimeConfigured:     true,
		MediaBridgeConfigured: true,
		MaxSessions:           capacity,
		ActiveSessions:        active,
		ControlPlaneConnected: true,
		ProtocolVersion:       pb.ProtocolVersion_PROTOCOL_VERSION_V1,
	}}
}

func TestCandidates(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*integration.Status)
		want   int
	}{
		{"unknown capacity", func(s *integration.Status) { s.MaxSessions = 0 }, 0},
		{"paused", func(s *integration.Status) { s.AdmissionPaused = true }, 0},
		{"full", func(s *integration.Status) { s.ActiveSessions = 127; s.PendingSessions = 1 }, 0},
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
			p := readyWorker(128, 0)
			test.change(&p.Status)
			service := NewService([]*probe{p, p})
			service.refresh(t.Context())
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
		workers[i] = readyWorker(128, 0)
	}
	service := NewService(workers)
	service.refresh(t.Context())
	var wg sync.WaitGroup
	release := make(chan struct{})
	results := make(chan uuid.UUID, 100)
	for range cap(results) {
		wg.Go(func() {
			for _, id := range service.Candidates(t.Context(), nil) {
				results <- id
				<-release
				return
			}
			results <- uuid.Nil
		})
	}

	counts := map[uuid.UUID]int{}
	for range cap(results) {
		counts[<-results]++
	}
	close(release)
	wg.Wait()
	for _, w := range workers {
		if got := counts[uuid.MustParse(w.InstanceID)]; got != 25 {
			t.Fatalf("worker got %d selections", got)
		}
	}
}

func TestProjectedCapacity(t *testing.T) {
	a := readyWorker(2, 1)
	b := readyWorker(8, 4)
	s := NewService([]*probe{a, b})
	s.refresh(t.Context())
	first, id := s.reserve(nil)
	if first != b {
		t.Fatal("expected lower projected utilization")
	}
	s.release(id)
	b.Draining = true
	s.refresh(t.Context())
	only, id := s.reserve(nil)
	if only != a || !s.Ready() {
		t.Fatal("expected last available slot")
	}
	if other, _ := s.reserve(nil); other != nil {
		t.Fatal("reserved beyond capacity")
	}
	s.release(id)
	s.workers[0].checked = time.Now().Add(-statusTTL)
	if s.Ready() {
		t.Fatal("stale health accepted")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	go func() { defer close(done); s.Run(ctx) }()
	deadline := time.Now().Add(2 * time.Second)
	for !s.Ready() {
		if time.Now().After(deadline) {
			t.Fatal("monitor did not refresh")
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	<-done
}

func TestPlacementAccountsForCPU(t *testing.T) {
	hot, idle := readyWorker(10, 1), readyWorker(10, 3)
	hot.CPUPercent, idle.CPUPercent = 85, 10
	s := NewService([]*probe{hot, idle})
	s.refresh(t.Context())
	if chosen, _ := s.reserve(nil); chosen != idle {
		t.Fatal("expected worker with more CPU headroom")
	}
}

func TestPausedWorkerStillOwnsExistingCalls(t *testing.T) {
	worker := readyWorker(10, 5)
	worker.AdmissionPaused = true
	s := NewService([]*probe{worker})
	s.refresh(t.Context())
	owner, err := s.Owner(t.Context(), uuid.MustParse(worker.InstanceID))
	if err != nil || owner != worker || !s.Ready() {
		t.Fatal("admission pause must preserve health and owner routing")
	}
}
