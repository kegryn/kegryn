package authentication

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/identity/sessions"
)

func startFlow(ctx context.Context, q *sqlc.Queries, token string) (Result, error) {
	return view(q.CreateAuthFlow(ctx, sqlc.CreateAuthFlowParams{
		ID:        uuid.New(),
		TokenHash: sessions.Digest(token),
		ExpiresAt: sessions.Timestamp(time.Now().Add(TTL)),
	}))
}

func (s Service) Current(ctx context.Context, token string) (Result, error) {
	flow, err := sqlc.New(s.DB).GetCurrentAuthFlow(ctx, sqlc.GetCurrentAuthFlowParams{
		TokenHash: sessions.Digest(token),
	})
	if err != nil {
		return Result{}, err
	}
	return Result{
		State:     flow.State,
		Version:   flow.Version,
		Email:     flow.Identifier,
		Method:    flow.Method,
		Recovery:  flow.Recovery,
		ExpiresAt: flow.ExpiresAt.Time,
	}, nil
}
