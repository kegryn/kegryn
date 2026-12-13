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
	var locked uuid.UUID
	err = tx.QueryRow(ctx, `SELECT id FROM agents WHERE organization_id=$1 AND id=$2 AND deleted_at IS NULL FOR UPDATE`, org, agent).Scan(&locked)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE agent_tools SET status='disabled',deleted_at=clock_timestamp()
 WHERE organization_id=$1 AND agent_id=$2 AND name=$3 AND operation='invoke' AND status='active'
 AND ($4::text='disabled' OR configuration->>'mode' IS DISTINCT FROM $4 OR configuration->>'binding' IS DISTINCT FROM $5)`, org, agent, name, mode, c.binding())
	if err != nil {
		return err
	}
	if mode != "disabled" {
		tag, err := tx.Exec(ctx, `INSERT INTO action_residency(organization_id,region) VALUES($1,$2)
  ON CONFLICT (organization_id) DO UPDATE SET region=excluded.region WHERE action_residency.region=excluded.region`, org, c.Region)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return denied
		}
		_, err = tx.Exec(ctx, `INSERT INTO agent_tools(organization_id,agent_id,name,operation,description,input_schema,configuration,created_at)
 VALUES($1,$2,$3,'invoke',$4,'{"type":"object","properties":{},"additionalProperties":false}',
 jsonb_build_object('mode',$5::text,'binding',$6::text,'region',$7::text),clock_timestamp())
 ON CONFLICT (agent_id,name,operation) WHERE status='active' AND deleted_at IS NULL DO NOTHING`, org, agent, name, c.Description, mode, c.binding(), c.Region)
		if err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, `INSERT INTO action_events(organization_id,agent_id,name,operation,decision,actor_id)
 VALUES($1,$2,$3,'permission',$4,$5)`, org, agent, name, mode, actor)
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
	var mode string
	err := s.db.QueryRow(ctx, `SELECT mode FROM live_external_actions
 WHERE organization_id=$1 AND session_id=$2 AND name=$3 AND binding=$4`, org, session, name, c.binding()).Scan(&mode)
	if errors.Is(err, pgx.ErrNoRows) {
		return "denied", nil
	}
	return mode, err
}

func (s *Service) Decide(ctx context.Context, org, id, actor uuid.UUID, approve bool) error {
	if actor == uuid.Nil {
		return denied
	}
	tag, err := s.db.Exec(ctx, `INSERT INTO action_decisions(invocation_id,actor_id,approved)
 SELECT i.id,$3,$4 FROM tool_invocations i JOIN live_external_actions t
 ON t.session_id=i.session_id AND t.tool_id=i.tool_id AND t.generation=i.session_generation
 WHERE i.organization_id=$1 AND i.id=$2 AND i.state='pending' AND t.mode='approval'
 AND i.created_at>clock_timestamp()-interval '30 seconds'
 FOR UPDATE OF i ON CONFLICT DO NOTHING`, org, id, actor, approve)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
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
	var id uuid.UUID
	err := s.db.QueryRow(ctx, `INSERT INTO tool_invocations(organization_id,session_id,agent_id,tool_id,
 operation,task_id,session_generation,arguments_digest,state,created_at)
 SELECT organization_id,session_id,agent_id,tool_id,'invoke',$9,generation,$10,'pending',clock_timestamp()
 FROM live_external_actions WHERE organization_id=$1 AND session_id=$2 AND call_id=$3 AND agent_id=$4
 AND runtime_instance_id=$5 AND generation=$6 AND name=$7 AND binding=$8 FOR SHARE
 ON CONFLICT (session_id,task_id) DO NOTHING RETURNING id`, r.OrganizationID, r.SessionID, r.CallID, r.AgentID,
		r.InstanceID, int64(r.Generation), r.ToolName, c.binding(), r.TaskID, digest[:]).Scan(&id)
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
		_, _ = s.db.Exec(cleanup, `UPDATE tool_invocations SET state='denied',completed_at=clock_timestamp()
    WHERE id=$1 AND state='pending'`, id)
	}()
	wait, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	for {
		var decision string
		err = s.db.QueryRow(wait, `SELECT CASE WHEN t.mode='automatic' OR d.approved THEN 'allow'
 WHEN d.approved=false THEN 'deny' ELSE 'wait' END
 FROM tool_invocations i JOIN live_external_actions t ON t.session_id=i.session_id
 AND t.tool_id=i.tool_id AND t.generation=i.session_generation
 LEFT JOIN action_decisions d ON d.invocation_id=i.id
 WHERE i.id=$1 AND t.runtime_instance_id=$2 AND i.state='pending'`, id, r.InstanceID).Scan(&decision)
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
	var expires time.Time
	err = s.db.QueryRow(wait, `WITH live AS (SELECT * FROM live_external_actions
 WHERE session_id=$2 AND runtime_instance_id=$3 AND binding=$4 FOR SHARE)
 UPDATE tool_invocations i SET state='authorized',authorized_at=statement_timestamp(),
 expires_at=statement_timestamp()+interval '10 seconds' FROM live t WHERE i.id=$1 AND i.state='pending'
 AND i.session_id=t.session_id AND i.tool_id=t.tool_id AND i.session_generation=t.generation
 AND i.created_at>clock_timestamp()-interval '30 seconds'
 AND (t.mode='automatic' OR EXISTS(SELECT 1 FROM action_decisions WHERE invocation_id=i.id AND approved))
 RETURNING i.expires_at`, id, r.SessionID, r.InstanceID, c.binding()).Scan(&expires)
	if errors.Is(err, pgx.ErrNoRows) {
		return zero, denied
	}
	if err != nil {
		return zero, err
	}
	granted = true
	token, err := s.keys.Sign(ctx, authorization.Claims{Audience: audience, InvocationID: id, CallID: r.CallID,
		AgentID: r.AgentID, SessionID: r.SessionID, InstanceID: r.InstanceID, OrganizationID: r.OrganizationID,
		Generation: int64(r.Generation), ArgumentsDigest: digest[:], ExpiresAt: expires})
	if err != nil {
		return zero, err
	}
	return authorization.Grant{Token: Prefix + token, ExpiresAt: expires}, nil
}
