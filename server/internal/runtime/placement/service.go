package placement

import (
	"context"
	"iter"
	"sync"
	"time"

	"github.com/google/uuid"
	integration "github.com/kegryn/kegryn/server/internal/integrations/runtime"
)

type Service struct {
	mu      sync.Mutex
	workers []workerState
	pending map[uuid.UUID]uint64
	next    int
}

func NewService[T Worker](clients []T) *Service {
	s := &Service{pending: make(map[uuid.UUID]uint64)}
	for _, client := range clients {
		s.workers = append(s.workers, workerState{client: client})
	}
	return s
}

// Ready reports fleet health. A full worker still serves existing calls.
func (s *Service) Ready() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for _, w := range s.workers {
		if w.ready(now) {
			return true
		}
	}
	return false
}

// reserve weights projected session utilization and CPU equally. Rotate ties and charge
// in-flight starts by boot ID, even when two endpoints point at one worker.
func (s *Service) reserve(seen map[uuid.UUID]bool) (Worker, uuid.UUID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	best := -1
	var bestScore float64
	for offset := range s.workers {
		i := (s.next + offset) % len(s.workers)
		w := s.workers[i]
		if seen[w.id] || !w.ready(now) {
			continue
		}
		limit := uint64(w.status.MaxSessions)
		used := uint64(w.status.ActiveSessions) + uint64(w.status.PendingSessions) + s.pending[w.id]
		if used >= limit || w.status.AdmissionPaused {
			continue
		}
		score := float64(used+1)/float64(limit) + float64(w.status.CPUPercent)/100
		if best < 0 || score < bestScore {
			best, bestScore = i, score
		}
	}
	if best < 0 {
		return nil, uuid.Nil
	}
	w := s.workers[best]
	s.next = (best + 1) % len(s.workers)
	s.pending[w.id]++
	return w.client, w.id
}

func (s *Service) release(id uuid.UUID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending[id] <= 1 {
		delete(s.pending, id)
	} else {
		s.pending[id]--
	}
}

// Candidates holds a local reservation only while the caller attempts admission.
// The worker authoritatively checks its capacity across all Go replicas.
func (s *Service) Candidates(ctx context.Context, owner *uuid.UUID) iter.Seq2[Worker, uuid.UUID] {
	return func(yield func(Worker, uuid.UUID) bool) {
		if owner != nil {
			if client, err := s.Owner(ctx, *owner); err == nil {
				yield(client, *owner)
			}
			return
		}
		seen := make(map[uuid.UUID]bool)
		for ctx.Err() == nil {
			client, id := s.reserve(seen)
			if client == nil {
				return
			}
			seen[id] = true
			more := func() bool {
				defer s.release(id)
				return yield(client, id)
			}()
			if !more {
				return
			}
		}
	}
}

// Owner rechecks the boot identity before teardown. Draining and full workers
// remain addressable, but a restarted process cannot inherit an old session.
func (s *Service) Owner(ctx context.Context, id uuid.UUID) (Worker, error) {
	s.mu.Lock()
	var clients []Worker
	for _, w := range s.workers {
		if w.id == id || w.id == uuid.Nil {
			clients = append(clients, w.client)
		}
	}
	s.mu.Unlock()
	for _, client := range clients {
		status, err := probeStatus(ctx, client)
		if err == nil && id != uuid.Nil && status.InstanceID == id.String() {
			return client, nil
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return nil, ErrOwnerUnavailable
}

func probeStatus(ctx context.Context, client Worker) (integration.Status, error) {
	probe, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	return client.GetStatus(probe)
}
