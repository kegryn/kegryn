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
	"github.com/kegryn/kegryn/server/pkg/apperror"
)

type Service struct {
	repository *Repository
	policy     *entitlements.Service
}

func NewService(repository *Repository, policy *entitlements.Service) *Service {
	return &Service{
		repository: repository,
		policy:     policy,
	}
}

func (s *Service) List(ctx context.Context, org, agent uuid.UUID) ([]Permission, error) {
	row, err := s.repository.permission(ctx, org, agent)
	if err != nil {
		return nil, agentError(err)
	}
	var ttl *int32
	if row.TtlSeconds != 0 {
		ttl = &row.TtlSeconds
	}
	return []Permission{
		{
			Name:            CallStatus,
			Operation:       "read",
			Enabled:         row.AllowCallStatus,
			TokenTTLSeconds: ttl,
		},
	}, nil
}

func (s *Service) Set(
	ctx context.Context,
	org, agent uuid.UUID,
	name string,
	req SetPermissionRequest,
) error {
	if name != CallStatus {
		return apperror.NewBadRequest("unsupported agent tool")
	}
	if req.Enabled == nil {
		return apperror.NewBadRequest("enabled is required")
	}
	var ttl int32
	if req.TokenTTLSeconds != nil {
		ttl = *req.TokenTTLSeconds
		if !*req.Enabled || ttl < 1 || ttl > 9 {
			return apperror.NewBadRequest(
				"custom token TTL requires an enabled tool and must be 1 to 9 seconds",
			)
		}
	}
	if *req.Enabled {
		if err := s.policy.CheckToolAccess(ctx, org, ttl != 0); err != nil {
			return err
		}
	}
	return agentError(s.repository.set(ctx, org, agent, *req.Enabled, ttl))
}

func agentError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.NewNotFound("agent not found")
	}
	return err
}

type Gateway struct {
	policy        *entitlements.Service
	queries       *sqlc.Queries
	verifier      authorization.Verifier
	input, output *CompiledSchema
}

func NewGateway(
	ctx context.Context,
	queries *sqlc.Queries,
	verifier authorization.Verifier,
	policy *entitlements.Service,
) (*Gateway, error) {
	version, err := queries.GetCallStatusToolVersion(ctx)
	if err != nil {
		return nil, err
	}
	input, err := CompileSchema(version.InputSchema)
	if err != nil {
		return nil, err
	}
	output, err := CompileSchema(version.OutputSchema)
	if err != nil {
		return nil, err
	}
	return &Gateway{
		policy:   policy,
		queries:  queries,
		verifier: verifier,
		input:    input,
		output:   output,
	}, nil
}

// Execute reads call_status and consumes the signed grant in one database
// statement. The caller cannot supply a different call or change the arguments.
func (g *Gateway) Execute(ctx context.Context, req Execution) ([]byte, error) {
	if g.verifier == nil || g.queries == nil {
		return nil, errors.New("gateway unavailable")
	}
	if req.InstanceID == uuid.Nil || req.SessionID == uuid.Nil ||
		len(req.TaskID) == 0 || len(req.TaskID) > 256 || len(req.Arguments) > maxSchemaBytes {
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
	if err != nil || g.input.Validate(req.Arguments) != nil {
		return nil, authorization.ErrDenied
	}
	checkCtx, finish := observability.BeginDecision(ctx, "authorization", "tool_consume", pgx.ErrNoRows)
	state, err := g.queries.ConsumeToolInvocation(checkCtx, sqlc.ConsumeToolInvocationParams{
		AllowCustomPolicy: custom,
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
	result, err := json.Marshal(map[string]string{"state": state})
	if err != nil {
		return nil, err
	}
	if err := g.output.Validate(result); err != nil {
		return nil, err
	}
	return result, nil
}
