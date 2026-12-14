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
	pb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/runtime/authorization"
	"github.com/kegryn/kegryn/server/internal/runtime/tools"
)

type Service struct {
	region     string
	repository *Repository
	catalog    map[key]connector
	client     *http.Client
	keys       *authorization.Keys
}

func New(db Database, path, region string) (*Service, error) {
	s := &Service{
		region:     region,
		repository: NewRepository(db),
		client: &http.Client{
			Timeout:       4 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
	var err error
	s.catalog, err = loadRegistry(path, region)
	if err != nil {
		return nil, err
	}
	if len(s.catalog) == 0 {
		return s, nil
	}
	s.keys, err = authorization.NewKeys()
	if err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Service) Definitions(ctx context.Context, org, session uuid.UUID) ([]*pb.ExternalAction, error) {
	if len(s.catalog) == 0 {
		return nil, nil
	}
	rows, err := s.repository.ListSessionActions(ctx, sqlc.ListSessionActionsParams{
		OrganizationID: org, SessionID: session, Region: s.region,
	})
	if err != nil {
		return nil, err
	}
	result := make([]*pb.ExternalAction, 0, len(rows))
	for _, row := range rows {
		if c, ok := s.catalog[key{org, row.Name}]; ok && c.binding() == row.Binding {
			result = append(result, &pb.ExternalAction{Name: c.Name, Description: c.Description})
		}
	}
	return result, nil
}

func (s *Service) Set(ctx context.Context, org, agent, actor uuid.UUID, name, mode string) error {
	if actor == uuid.Nil || !namePattern.MatchString(name) {
		return denied
	}
	c, ok := s.catalog[key{org, name}]
	if mode != "disabled" && (!ok || (mode != "automatic" && mode != "approval")) {
		return denied
	}
	return s.repository.setPermission(ctx, org, agent, actor, name, mode, c)
}

func (s *Service) Simulate(ctx context.Context, org, session uuid.UUID, name string) (string, error) {
	c, ok := s.catalog[key{org, name}]
	if !ok {
		return "denied", nil
	}
	mode, err := s.repository.SimulateAction(ctx, sqlc.SimulateActionParams{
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
	affected, err := s.repository.DecideAction(ctx, sqlc.DecideActionParams{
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
	if !ok || !validRequest(r, digest[:]) {
		return zero, denied
	}
	id, err := s.repository.RequestAction(ctx, sqlc.RequestActionParams{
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
		_ = s.repository.DenyPendingAction(cleanup, sqlc.DenyPendingActionParams{InvocationID: id})
	}()
	wait, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	for {
		decision, err := s.repository.GetActionDecision(wait, sqlc.GetActionDecisionParams{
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
	expires, err := s.repository.AuthorizeAction(wait, sqlc.AuthorizeActionParams{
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
	name, err := s.repository.GetAuthorizedActionName(ctx, sqlc.GetAuthorizedActionNameParams{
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
	affected, err := s.repository.ConsumeAction(ctx, sqlc.ConsumeActionParams{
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
	affected, err = s.repository.CompleteAction(cleanup, sqlc.CompleteActionParams{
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

func (s *Service) available(ctx context.Context, org uuid.UUID) bool {
	mismatch, err := s.repository.ActionRegionMismatch(ctx, sqlc.ActionRegionMismatchParams{OrganizationID: org, Region: s.region})
	return err == nil && !mismatch
}

func (s *Service) Pending(ctx context.Context, org uuid.UUID) ([]sqlc.ListPendingActionsRow, error) {
	return s.repository.ListPendingActions(ctx, sqlc.ListPendingActionsParams{OrganizationID: org})
}

func (s *Service) Report(ctx context.Context, org, call uuid.UUID, after int64, receipts bool) ([]sqlc.ActionEvent, error) {
	return s.repository.events(ctx, org, call, after, receipts)
}

func (s *Service) Permissions(ctx context.Context, org, agent uuid.UUID) ([]Permission, error) {
	rows, err := s.repository.ListActionPermissions(ctx, sqlc.ListActionPermissionsParams{
		OrganizationID: org, AgentID: agent,
	})
	if err != nil {
		return nil, err
	}
	modes := map[string]string{}
	for _, row := range rows {
		if c, ok := s.catalog[key{org, row.Name}]; ok && c.binding() == row.Binding {
			modes[row.Name] = row.Mode
		}
	}
	list := []Permission{}
	for k, c := range s.catalog {
		if k.org != org {
			continue
		}
		mode := modes[c.Name]
		if mode == "" {
			mode = "disabled"
		}
		list = append(list, Permission{Name: c.Name, Description: c.Description, Region: c.Region, Mode: mode})
	}
	return list, nil
}
