package actions

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/runtime/tools"
)

const Prefix = "action."
const audience = "kegryn-external-action"

type receipt struct {
	ID    uuid.UUID `json:"invocation_id"`
	State string    `json:"state"`
}

func (s *Service) Execute(ctx context.Context, r tools.Execution) ([]byte, error) {
	if s.keys == nil || !strings.HasPrefix(r.Token, Prefix) || string(r.Arguments) != "{}" {
		return nil, denied
	}
	claims, err := s.keys.Verify(ctx, strings.TrimPrefix(r.Token, Prefix))
	digest := sha256.Sum256(r.Arguments)
	if err != nil || claims.Audience != audience || claims.InstanceID != r.InstanceID || claims.SessionID != r.SessionID ||
		!bytes.Equal(digest[:], claims.ArgumentsDigest) || !time.Now().Before(claims.ExpiresAt) {
		return nil, denied
	}
	id := claims.InvocationID
	name, err := s.queries.GetAuthorizedActionName(ctx, sqlc.GetAuthorizedActionNameParams{
		InvocationID: id, OrganizationID: claims.OrganizationID,
	})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	c, ok := s.catalog[key{claims.OrganizationID, name}]
	if !ok {
		return nil, denied
	}
	// Commit consumption before contacting the connector. Never hold database
	// locks over HTTP, and never resubmit an ambiguous write.
	affected, err := s.queries.ConsumeAction(ctx, sqlc.ConsumeActionParams{
		InvocationID: id, OrganizationID: claims.OrganizationID, SessionID: r.SessionID,
		InstanceID: r.InstanceID, Generation: claims.Generation, CallID: claims.CallID,
		AgentID: claims.AgentID, Binding: c.binding(), Name: name, TaskID: r.TaskID, ArgumentsDigest: digest[:],
	})
	if err != nil {
		return nil, err
	}
	if affected != 1 {
		return nil, denied
	}
	state := s.dispatch(ctx, c, id, claims.CallID, claims.AgentID)
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	defer cancel()
	affected, err = s.queries.CompleteAction(cleanup, sqlc.CompleteActionParams{
		InvocationID: id, State: state,
	})
	if err != nil {
		return nil, err
	}
	if affected != 1 {
		return nil, denied
	}
	return json.Marshal(receipt{id, state})
}

func (s *Service) dispatch(ctx context.Context, c connector, id, call, agent uuid.UUID) string {
	body, _ := json.Marshal(map[string]string{"action": c.Name, "organization_id": c.Organization.String(),
		"invocation_id": id.String(), "call_id": call.String(), "agent_id": agent.String(),
		"issued_at": time.Now().UTC().Format(time.RFC3339)})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, bytes.NewReader(body))
	if err != nil {
		return "failed"
	}
	// Go can automatically replay an idempotent request on a stale connection.
	req.GetBody = nil
	mac := hmac.New(sha256.New, []byte(c.Secret))
	mac.Write(body)
	req.Header.Set("X-Kegryn-Signature", hex.EncodeToString(mac.Sum(nil)))
	req.Header.Set("Idempotency-Key", id.String())
	req.Header.Set("Content-Type", "application/json")
	response, err := s.client.Do(req)
	if err != nil {
		return "unknown"
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case 200, 201, 204:
		return "succeeded"
	case 400, 401, 403, 404, 422:
		return "failed"
	default:
		return "unknown"
	}
}
