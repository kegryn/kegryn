package authorization

import (
	"context"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/billing/usage"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/observability"
	"go.opentelemetry.io/otel/trace"
)

type Service struct {
	db     *pgxpool.Pool
	meter  *usage.Service
	signer Signer
	policy *entitlements.Service
}

func NewService(
	db *pgxpool.Pool,
	meter *usage.Service,
	signer Signer,
	policy *entitlements.Service,
) *Service {
	return &Service{
		db:     db,
		meter:  meter,
		signer: signer,
		policy: policy,
	}
}

// Authorize signs only the binding returned by the atomic call and policy check.
func (s *Service) Authorize(ctx context.Context, req Request) (Grant, error) {
	if err := req.validate(); err != nil {
		return Grant{}, err
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Grant{}, err
	}
	defer tx.Rollback(ctx)
	custom := false
	if req.ToolName != "search_knowledge" {
		custom, err = s.policy.WithTx(tx).CustomTokenPolicies(ctx, req.OrganizationID)
		if errors.Is(err, entitlements.ErrDenied) {
			return Grant{}, ErrDenied
		}
		if err != nil {
			return Grant{}, err
		}
	}
	checkCtx, finish := observability.BeginDecision(ctx, "authorization", "tool_policy", pgx.ErrNoRows)
	row, err := sqlc.New(tx).AuthorizeToolInvocation(checkCtx, sqlc.AuthorizeToolInvocationParams{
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

	if row.ToolName != "search_knowledge" {
		if err = s.meter.ChargeToken(ctx, tx, row); err != nil {
			return Grant{}, err
		}
	}
	token, err := s.signer.Sign(ctx, Claims{
		ToolName:        row.ToolName,
		ToolVersion:     row.ToolVersion,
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
	if err = tx.Commit(ctx); err != nil {
		return Grant{}, err
	}
	return Grant{
		Token:     token,
		ExpiresAt: row.ExpiresAt.Time,
	}, nil
}

// Signer must implement the configured hybrid signature policy.
// No unsigned or single-signature fallback is permitted.
type Signer interface {
	Sign(context.Context, Claims) (string, error)
}

type Verifier interface {
	Verify(context.Context, string) (Claims, error)
}

// Keys live only for this server process. Restart invalidates outstanding grants.
type Keys struct {
	ed ed25519.PrivateKey
	pq *mldsa.PrivateKey
}

func NewKeys() (*Keys, error) {
	_, ed, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	pq, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		return nil, err
	}
	return &Keys{
		ed: ed,
		pq: pq,
	}, nil
}

func (k *Keys) Sign(ctx context.Context, c Claims) (_ string, resultErr error) {
	ctx, finish := observability.Begin(ctx, "authorization", "tool_sign", trace.SpanKindInternal)
	defer func() { finish(resultErr) }()

	if err := ctx.Err(); err != nil {
		return "", err
	}
	body, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	sig, err := k.pq.Sign(nil, body, &mldsa.Options{Context: Audience})
	if err != nil {
		return "", err
	}
	signed := append(ed25519.Sign(k.ed, body), sig...)
	return base64.RawURLEncoding.EncodeToString(append(signed, body...)), nil
}
