package authentication

import (
	"context"
	"errors"
	"testing"
	"time"
)

type memoryRepository struct {
	flows    map[string]Flow
	conflict bool
}

func (r *memoryRepository) Create(_ context.Context, key string, f Flow) error {
	if _, ok := r.flows[key]; ok {
		return ErrConflict
	}
	r.flows[key] = f
	return nil
}

func (r *memoryRepository) Get(_ context.Context, key string) (Flow, error) {
	f, ok := r.flows[key]
	if !ok {
		return Flow{}, ErrInvalidFlow
	}
	return f, nil
}

func (r *memoryRepository) Replace(_ context.Context, key string, version int64, next Flow) error {
	f, ok := r.flows[key]
	if !ok {
		return ErrInvalidFlow
	}
	if r.conflict || f.Version != version {
		return ErrConflict
	}
	r.flows[key] = next
	return nil
}

func newTestService(t *testing.T) (*Service, *memoryRepository) {
	t.Helper()
	repo := &memoryRepository{flows: make(map[string]Flow)}
	service, err := NewService(repo)
	if err != nil {
		t.Fatal(err)
	}
	service.now = func() time.Time { return time.Unix(1000, 0).UTC() }
	return service, repo
}

func TestFlowMethodSwitching(t *testing.T) {
	ctx := context.Background()
	s, repo := newTestService(t)
	token, start, err := s.Start(ctx)
	if err != nil || len(token) != 64 || start.State != StateIdentify || start.Version != 1 {
		t.Fatalf("start failed: %v", err)
	}
	if _, ok := repo.flows[token]; ok {
		t.Fatal("raw token persisted")
	}
	if _, err := s.SelectMethod(ctx, token, MethodPassword); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("method before identification: %v", err)
	}
	f, err := s.Identify(ctx, token, " User@example.com ")
	if err != nil || f.Identifier != "user@example.com" || f.State != StateMethod || f.Version != 2 {
		t.Fatalf("identify failed: %+v %v", f, err)
	}
	f, err = s.SelectMethod(ctx, token, MethodPassword)
	if err != nil || f.State != StatePassword || f.Version != 3 {
		t.Fatalf("password selection failed: %+v %v", f, err)
	}
	f, err = s.SelectMethod(ctx, token, MethodEmailOTP)
	if err != nil || f.State != StateEmailVerification || f.Version != 4 {
		t.Fatalf("method switch failed: %+v %v", f, err)
	}
	f, err = s.Identify(ctx, token, "other@example.com")
	if err != nil || f.Method != "" || f.State != StateMethod || f.Version != 5 || !f.ExpiresAt.Equal(start.ExpiresAt) {
		t.Fatalf("identifier change failed: %+v %v", f, err)
	}
	if err := s.Cancel(ctx, token); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, token); !errors.Is(err, ErrInvalidFlow) {
		t.Fatalf("cancelled flow accepted: %v", err)
	}
}

func TestFlowExpiryAndConflict(t *testing.T) {
	ctx := context.Background()
	s, repo := newTestService(t)
	token, flow, err := s.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	repo.conflict = true
	if _, err := s.Identify(ctx, token, "user@example.com"); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected conflict: %v", err)
	}
	repo.conflict = false
	if _, err := s.Identify(ctx, token, "Display <user@example.com>"); !errors.Is(err, ErrInvalidIdentifier) {
		t.Fatalf("invalid identifier accepted: %v", err)
	}
	s.now = func() time.Time { return flow.ExpiresAt }
	if _, err := s.Identify(ctx, token, "user@example.com"); !errors.Is(err, ErrExpiredFlow) {
		t.Fatalf("expired flow accepted: %v", err)
	}
}
