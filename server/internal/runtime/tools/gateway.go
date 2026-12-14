package tools

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/observability"
	"github.com/kegryn/kegryn/server/internal/runtime/authorization"
)

type Gateway struct {
	policy   *entitlements.Service
	queries  *sqlc.Queries
	verifier authorization.Verifier
}

func NewGateway(queries *sqlc.Queries, verifier authorization.Verifier, policy *entitlements.Service) *Gateway {
	return &Gateway{policy: policy, queries: queries, verifier: verifier}
}

// Execute reads call_status and consumes the signed grant in one database
// statement. The caller cannot supply a different call or change the arguments.
func (g *Gateway) Execute(ctx context.Context, req Execution) ([]byte, error) {
	if g.verifier == nil || g.queries == nil {
		return nil, errors.New("gateway unavailable")
	}
	if req.InstanceID == uuid.Nil || req.SessionID == uuid.Nil ||
		len(req.TaskID) == 0 || len(req.TaskID) > 256 || string(req.Arguments) != "{}" {
		return nil, authorization.ErrDenied
	}
	claims, err := g.verifier.Verify(ctx, req.Token)
	if err != nil {
		return nil, authorization.ErrDenied
	}
	digest := sha256.Sum256(req.Arguments)
	if claims.Audience != authorization.Audience || claims.InstanceID != req.InstanceID ||
		claims.SessionID != req.SessionID ||
		!time.Now().Before(claims.ExpiresAt) ||
		subtle.ConstantTimeCompare(digest[:], claims.ArgumentsDigest) != 1 {
		return nil, authorization.ErrDenied
	}
	custom, err := g.policy.CustomTokenPolicies(ctx, claims.OrganizationID)
	if err != nil {
		return nil, authorization.ErrDenied
	}
	checkCtx, finish := observability.BeginDecision(ctx, "authorization", "tool_consume", pgx.ErrNoRows)
	state, err := g.queries.ConsumeToolInvocation(checkCtx, sqlc.ConsumeToolInvocationParams{AllowCustomPolicy: custom,
		ID:                claims.InvocationID,
		OrganizationID:    claims.OrganizationID,
		SessionID:         claims.SessionID,
		SessionGeneration: claims.Generation,
		InstanceID:        req.InstanceID,
		TaskID:            req.TaskID,
		CallID:            claims.CallID,
		AgentID:           claims.AgentID,
		ArgumentsDigest:   digest[:],
	})
	finish(err)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, authorization.ErrDenied
	}
	if err != nil {
		return nil, err
	}
	return json.Marshal(map[string]string{"state": state})
}
