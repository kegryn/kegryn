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
