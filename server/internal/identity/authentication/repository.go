package authentication

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/identity/session"
)

func startFlow(ctx context.Context, q *sqlc.Queries, token string) (Result, error) {
	return view(q.CreateAuthFlow(ctx, sqlc.CreateAuthFlowParams{
		ID:        uuid.New(),
		TokenHash: session.Digest(token),
		ExpiresAt: session.Timestamp(time.Now().Add(TTL)),
	}))
}
