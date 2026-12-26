package tools

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/observability"
	"github.com/kegryn/kegryn/server/internal/platform/knowledge"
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

type builtinKey struct {
	name    string
	version int32
}

type builtin struct {
	input, output *CompiledSchema
	kind          string
}

type Gateway struct {
	policy        *entitlements.Service
	queries       *sqlc.Queries
	verifier      authorization.Verifier
	builtins      map[builtinKey]builtin
	knowledge     *knowledge.Index
	knowledgeRepo *knowledge.Repository
}

func NewGateway(
	ctx context.Context,
	queries *sqlc.Queries,
	verifier authorization.Verifier,
	policy *entitlements.Service,
	index *knowledge.Index,
) (*Gateway, error) {
	versions, err := queries.ListBuiltinToolVersions(ctx)
	if err != nil {
		return nil, err
	}
	builtins := make(map[builtinKey]builtin, len(versions))
	for _, version := range versions {
		if version.ExecutorKind != version.Name {
			return nil, errors.New("invalid builtin executor")
		}
		input, err := CompileSchema(version.InputSchema)
		if err != nil {
			return nil, err
		}
		output, err := CompileSchema(version.OutputSchema)
		if err != nil {
			return nil, err
		}
		builtins[builtinKey{version.Name, version.Version}] = builtin{input, output, version.ExecutorKind}
	}
	if _, ok := builtins[builtinKey{CallStatus, 1}]; !ok {
		return nil, errors.New("missing call status tool version")
	}
	if index != nil {
		if _, ok := builtins[builtinKey{"search_knowledge", 1}]; !ok {
			return nil, errors.New("missing knowledge search tool version")
		}
	}
	return &Gateway{
		policy: policy, queries: queries, verifier: verifier, builtins: builtins,
		knowledge: index, knowledgeRepo: knowledge.NewRepository(queries),
	}, nil
}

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
	tool, ok := g.builtins[builtinKey{claims.ToolName, claims.ToolVersion}]
	if !ok || tool.input.Validate(req.Arguments) != nil {
		return nil, authorization.ErrDenied
	}
	custom := false
	var query string
	if tool.kind == "search_knowledge" {
		var arguments struct {
			Query string `json:"query"`
		}
		if json.Unmarshal(req.Arguments, &arguments) != nil || strings.TrimSpace(arguments.Query) == "" {
			return nil, authorization.ErrDenied
		}
		if g.knowledge == nil {
			return nil, authorization.ErrDenied
		}
		query = arguments.Query
	} else {
		custom, err = g.policy.CustomTokenPolicies(ctx, claims.OrganizationID)
		if err != nil {
			return nil, authorization.ErrDenied
		}
	}
	checkCtx, finish := observability.BeginDecision(ctx, "authorization", "tool_consume", pgx.ErrNoRows)
	state, err := g.queries.ConsumeToolInvocation(checkCtx, sqlc.ConsumeToolInvocationParams{
		AllowCustomPolicy: custom,
		ToolName:          claims.ToolName,
		ToolVersion:       claims.ToolVersion,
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
	result, execErr := g.executeBuiltin(ctx, tool, claims, state, query)
	if execErr == nil {
		execErr = tool.output.Validate(result)
	}
	outcome := "succeeded"
	if execErr != nil {
		outcome = "failed"
	}
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	defer cancel()
	err = g.queries.FinishToolInvocation(finishCtx, sqlc.FinishToolInvocationParams{
		ID: claims.InvocationID, State: outcome,
	})
	if execErr != nil {
		return nil, execErr
	}
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (g *Gateway) executeBuiltin(
	ctx context.Context, tool builtin, claims authorization.Claims, state, query string,
) ([]byte, error) {
	switch tool.kind {
	case CallStatus:
		return json.Marshal(map[string]string{"state": state})
	case "search_knowledge":
		results, err := g.knowledge.Search(ctx, g.knowledgeRepo, knowledge.LiveSession{
			ID: claims.SessionID, InstanceID: claims.InstanceID, Generation: claims.Generation,
		}, query)
		if errors.Is(err, knowledge.ErrSessionInactive) || errors.Is(err, knowledge.ErrInvalidQuery) {
			return nil, authorization.ErrDenied
		}
		if err != nil {
			return nil, err
		}
		excerpts := make([]map[string]string, 0, len(results))
		for _, result := range results {
			excerpts = append(excerpts, map[string]string{
				"source_id": result.SourceID.String(), "text": result.Text,
			})
		}
		return json.Marshal(map[string]any{"excerpts": excerpts})
	default:
		return nil, authorization.ErrDenied
	}
}
