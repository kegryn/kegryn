package actions

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/runtime/authorization"
)

var denied = authorization.ErrDenied

func (s *Service) Set(ctx context.Context, org, agent, actor uuid.UUID, name, mode string) error {
	if actor == uuid.Nil || !namePattern.MatchString(name) {
		return denied
	}
	c, ok := s.catalog[key{org, name}]
	if mode != "disabled" && (!ok || (mode != "automatic" && mode != "approval")) {
		return denied
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	q := s.queries.WithTx(tx)
	_, err = q.LockToolAgent(ctx, sqlc.LockToolAgentParams{OrganizationID: org, ID: agent})
	if err != nil {
		return err
	}
	err = q.DisableChangedAction(ctx, sqlc.DisableChangedActionParams{
		OrganizationID: org, AgentID: agent, Name: name, Mode: mode, Binding: c.binding(),
	})
	if err != nil {
		return err
	}
	if mode != "disabled" {
		affected, err := q.PinActionRegion(ctx, sqlc.PinActionRegionParams{OrganizationID: org, Region: c.Region})
		if err != nil {
			return err
		}
		if affected != 1 {
			return denied
		}
		err = q.EnableAction(ctx, sqlc.EnableActionParams{
			OrganizationID: org, AgentID: agent, Name: name, Description: c.Description,
			Mode: mode, Binding: c.binding(), Region: c.Region,
		})
		if err != nil {
			return err
		}
	}
	err = q.RecordActionPermission(ctx, sqlc.RecordActionPermissionParams{
		OrganizationID: org, AgentID: agent, Name: name, Decision: mode, ActorID: actor,
	})
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) Simulate(ctx context.Context, org, session uuid.UUID, name string) (string, error) {
	c, ok := s.catalog[key{org, name}]
	if !ok {
		return "denied", nil
	}
	mode, err := s.queries.SimulateAction(ctx, sqlc.SimulateActionParams{
		OrganizationID: org, SessionID: session, Name: name, Binding: c.binding(),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "denied", nil
	}
	return mode, err
}

func (s *Service) Decide(ctx context.Context, org, id, actor uuid.UUID, approve bool) error {
	if actor == uuid.Nil {
		return denied
	}
	affected, err := s.queries.DecideAction(ctx, sqlc.DecideActionParams{
		OrganizationID: org, InvocationID: id, ActorID: actor, Approved: approve,
	})
	if err != nil {
		return err
	}
	if affected != 1 {
		return denied
	}
	return nil
}

func (s *Service) Authorize(ctx context.Context, r authorization.Request) (authorization.Grant, error) {
	var zero authorization.Grant
	c, ok := s.catalog[key{r.OrganizationID, r.ToolName}]
	digest := sha256.Sum256([]byte("{}"))
	if !ok || r.Operation != "invoke" || r.Generation > math.MaxInt64 || len(r.TaskID) > 256 ||
		strings.TrimSpace(r.TaskID) == "" || !bytes.Equal(r.ArgumentsDigest, digest[:]) {
		return zero, denied
	}
	id, err := s.queries.RequestAction(ctx, sqlc.RequestActionParams{
		OrganizationID: r.OrganizationID, SessionID: r.SessionID, CallID: r.CallID, AgentID: r.AgentID,
		InstanceID: r.InstanceID, Generation: int64(r.Generation), Name: r.ToolName,
		Binding: c.binding(), TaskID: r.TaskID, ArgumentsDigest: digest[:],
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return zero, denied
	}
	if err != nil {
		return zero, err
	}
	granted := false
	defer func() {
		if granted {
			return
		}
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		_ = s.queries.DenyPendingAction(cleanup, sqlc.DenyPendingActionParams{InvocationID: id})
	}()
	wait, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	for {
		decision, err := s.queries.GetActionDecision(wait, sqlc.GetActionDecisionParams{
			InvocationID: id, InstanceID: r.InstanceID,
		})
		if errors.Is(err, pgx.ErrNoRows) || decision == "deny" {
			return zero, denied
		}
		if err != nil {
			return zero, err
		}
		if decision == "allow" {
			break
		}
		select {
		case <-wait.Done():
			return zero, denied
		case <-time.After(500 * time.Millisecond):
		}
	}
	expires, err := s.queries.AuthorizeAction(wait, sqlc.AuthorizeActionParams{
		InvocationID: id, SessionID: r.SessionID, InstanceID: r.InstanceID, Binding: c.binding(),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return zero, denied
	}
	if err != nil {
		return zero, err
	}
	granted = true
	token, err := s.keys.Sign(ctx, authorization.Claims{Audience: audience, InvocationID: id, CallID: r.CallID,
		AgentID: r.AgentID, SessionID: r.SessionID, InstanceID: r.InstanceID, OrganizationID: r.OrganizationID,
		Generation: int64(r.Generation), ArgumentsDigest: digest[:], ExpiresAt: expires.Time})
	if err != nil {
		return zero, err
	}
	return authorization.Grant{Token: Prefix + token, ExpiresAt: expires.Time}, nil
}
