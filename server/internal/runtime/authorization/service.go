package authorization

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/observability"
)

var ErrDenied = errors.New("tool authorization denied")

type Service struct {
	queries *sqlc.Queries
	signer  Signer
	policy  *entitlements.Service
}

func NewService(queries *sqlc.Queries, signer Signer, policy *entitlements.Service) *Service {
	return &Service{queries: queries, signer: signer, policy: policy}
}

// Authorize signs only the binding returned by the atomic call and policy check.
func (s *Service) Authorize(ctx context.Context, req Request) (Grant, error) {
	if err := req.validate(); err != nil {
		return Grant{}, err
	}

	custom, err := s.policy.CustomTokenPolicies(ctx, req.OrganizationID)
	if errors.Is(err, entitlements.ErrDenied) {
		return Grant{}, ErrDenied
	}
	if err != nil {
		return Grant{}, err
	}
	checkCtx, finish := observability.BeginDecision(ctx, "authorization", "tool_policy", pgx.ErrNoRows)
	row, err := s.queries.AuthorizeToolInvocation(checkCtx, sqlc.AuthorizeToolInvocationParams{
		AllowCustomPolicy: custom,
		OrganizationID:    req.OrganizationID,
		InstanceID:        req.InstanceID,
		SessionID:         req.SessionID,
		CallID:            req.CallID,
		AgentID:           req.AgentID,
		SessionGeneration: int64(req.Generation),
		ToolName:          req.ToolName,
		Operation:         req.Operation,
		TaskID:            req.TaskID,
		ArgumentsDigest:   req.ArgumentsDigest,
	})
	finish(err)
	if errors.Is(err, pgx.ErrNoRows) {
		return Grant{}, ErrDenied
	}
	if err != nil {
		return Grant{}, err
	}
	if !row.ExpiresAt.Valid {
		return Grant{}, errors.New("missing capability expiry")
	}

	token, err := s.signer.Sign(ctx, Claims{
		CallID:          req.CallID,
		AgentID:         row.AgentID,
		InstanceID:      req.InstanceID,
		InvocationID:    row.ID,
		OrganizationID:  row.OrganizationID,
		SessionID:       row.SessionID,
		Generation:      row.SessionGeneration,
		ArgumentsDigest: row.ArgumentsDigest,
		ExpiresAt:       row.ExpiresAt.Time,
		Audience:        Audience,
	})
	if err != nil {
		return Grant{}, err
	}
	return Grant{Token: token, ExpiresAt: row.ExpiresAt.Time}, nil
}
