package tools

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"time"

	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/runtime/authorization"
)

type Gateway struct {
	queries  *sqlc.Queries
	verifier authorization.Verifier
}

func NewGateway(queries *sqlc.Queries, verifier authorization.Verifier) *Gateway {
	return &Gateway{queries: queries, verifier: verifier}
}

// Consume verifies the capability and exact argument bytes before atomically
// claiming the invocation. Dispatch must use the returned persisted binding.
func (g *Gateway) Consume(
	ctx context.Context,
	token string,
	arguments []byte,
) (sqlc.ConsumeToolInvocationRow, error) {
	if g.verifier == nil || g.queries == nil {
		return sqlc.ConsumeToolInvocationRow{}, errors.New("gateway unavailable")
	}
	claims, err := g.verifier.Verify(ctx, token)
	if err != nil {
		return sqlc.ConsumeToolInvocationRow{}, errors.New("invalid capability")
	}
	digest := sha256.Sum256(arguments)
	if claims.Audience != authorization.Audience || !time.Now().Before(claims.ExpiresAt) ||
		subtle.ConstantTimeCompare(digest[:], claims.ArgumentsDigest) != 1 {
		return sqlc.ConsumeToolInvocationRow{}, errors.New("capability binding mismatch")
	}
	return g.queries.ConsumeToolInvocation(ctx, sqlc.ConsumeToolInvocationParams{
		ID:                claims.InvocationID,
		OrganizationID:    claims.OrganizationID,
		SessionID:         claims.SessionID,
		SessionGeneration: claims.Generation,
		ArgumentsDigest:   digest[:],
	})
}
