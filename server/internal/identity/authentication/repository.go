package authentication

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/pgconv"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/identity/sessions"
)

func startFlow(ctx context.Context, q *sqlc.Queries, token string) (AuthFlow, error) {
	return view(q.CreateAuthFlow(ctx, sqlc.CreateAuthFlowParams{
		ID:        uuid.New(),
		TokenHash: sessions.Digest(token),
		ExpiresAt: pgconv.TimeToTimestamptz(time.Now().Add(TTL)),
	}))
}

func (s Service) Current(ctx context.Context, token string) (AuthFlow, error) {
	flow, err := sqlc.New(s.DB).GetCurrentAuthFlow(ctx, sqlc.GetCurrentAuthFlowParams{
		TokenHash: sessions.Digest(token),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return AuthFlow{}, s.flowFailure(ctx, token, pgx.ErrNoRows)
	}
	if err != nil {
		return AuthFlow{}, err
	}
	return AuthFlow{
		State:     flow.State,
		Version:   flow.Version,
		Email:     flow.Identifier,
		Method:    flow.Method,
		Recovery:  flow.Recovery,
		ExpiresAt: flow.ExpiresAt.Time,
	}, nil
}

// A filtered lookup alone cannot distinguish an expired flow from an unknown token.
// This diagnostic read never authorizes a transition.
func (s Service) flowFailure(ctx context.Context, token string, fallback error) error {
	expired, err := sqlc.New(s.DB).AuthFlowExpired(ctx, sqlc.AuthFlowExpiredParams{
		TokenHash: sessions.Digest(token),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrDenied
	}
	if err != nil {
		return err
	}
	if expired {
		return ErrExpired
	}
	return fallback
}

// Keep failure events independent of rolled-back authentication transactions.
func (s Service) auditFailure(ctx context.Context, id uuid.UUID, method, route string, status int) error {
	return sqlc.New(s.DB).AuditAuthenticationFailure(ctx, sqlc.AuditAuthenticationFailureParams{
		AttemptID: id,
		Method:    method,
		Route:     route,
		Status:    int32(status),
	})
}
