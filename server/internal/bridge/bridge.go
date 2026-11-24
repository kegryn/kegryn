package bridge

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	tokenLifetime = 30 * time.Second
	maxRequestSize = 16 << 10
)

var (
	ErrUnauthorized = errors.New("unauthorized invocation")
	ErrInvalidToken = errors.New("invalid or expired tool token")
)

type Invocation struct {
	CallID    string `json:"call_id"`
	AgentID   string `json:"agent_id"`
	TaskID    string `json:"task_id"`
	ToolName  string `json:"tool_name"`
	Operation string `json:"operation"`
}

type Authorization struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

type InvocationVerifier interface {
	Verify(context.Context, pgx.Tx, Invocation) error
}

type PostgresVerifier struct{}

func (PostgresVerifier) Verify(
	ctx context.Context,
	tx pgx.Tx,
	invocation Invocation,
) error {
	var authorized bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM call_sessions AS calls
			JOIN agent_tasks AS tasks
			  ON tasks.call_id = calls.call_id
			 AND tasks.agent_id = calls.agent_id
			JOIN agent_tool_permissions AS permissions
			  ON permissions.agent_id = calls.agent_id
			WHERE calls.call_id = $1
			  AND calls.agent_id = $2
			  AND calls.status = 'active'
			  AND calls.ended_at IS NULL
			  AND tasks.task_id = $3
			  AND tasks.status = 'active'
			  AND permissions.tool_name = $4
			  AND permissions.operation = $5
			  AND permissions.enabled = TRUE
		)
	`, invocation.CallID, invocation.AgentID, invocation.TaskID,
		invocation.ToolName, invocation.Operation).Scan(&authorized)
	if err != nil {
		return fmt.Errorf("verify live invocation: %w", err)
	}
	if !authorized {
		return ErrUnauthorized
	}
	return nil
}

type Handler struct {
	pool     *pgxpool.Pool
	verifier InvocationVerifier
	now      func() time.Time
}

func NewHandler(pool *pgxpool.Pool) *Handler {
	return &Handler{
		pool:     pool,
		verifier: PostgresVerifier{},
		now:      time.Now,
	}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /internal/runtime/v1/tool-authorizations",
		h.requireClient("runtime", h.issue))
	mux.HandleFunc("POST /internal/runtime/v1/tool-authorizations/consume",
		h.requireClient("tool-gateway", h.consume))
}

func (h *Handler) requireClient(
	commonName string,
	next http.HandlerFunc,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil || len(r.TLS.VerifiedChains) == 0 ||
			len(r.TLS.PeerCertificates) == 0 ||
			r.TLS.PeerCertificates[0].Subject.CommonName != commonName {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next(w, r)
	}
}

func (h *Handler) issue(w http.ResponseWriter, r *http.Request) {
	var invocation Invocation
	if err := decodeJSON(w, r, &invocation); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	if !validInvocation(invocation) {
		writeError(w, http.StatusBadRequest, "invalid invocation")
		return
	}

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		writeError(w, http.StatusInternalServerError, "authorization unavailable")
		return
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	digest := sha256.Sum256([]byte(token))
	expiresAt := h.now().UTC().Add(tokenLifetime)

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "authorization unavailable")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	if err := h.verifier.Verify(r.Context(), tx, invocation); err != nil {
		writeError(w, http.StatusForbidden, "invocation is not authorized")
		return
	}
	_, err = tx.Exec(r.Context(), `
		INSERT INTO tool_invocation_tokens (
			token_hash, call_id, agent_id, task_id, tool_name, operation, expires_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, digest[:], invocation.CallID, invocation.AgentID, invocation.TaskID,
		invocation.ToolName, invocation.Operation, expiresAt)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "authorization unavailable")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusServiceUnavailable, "authorization unavailable")
		return
	}

	writeJSON(w, http.StatusCreated, Authorization{
		Token: token, ExpiresAt: expiresAt,
	})
}

func (h *Handler) consume(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Token string `json:"token"`
	}
	if err := decodeJSON(w, r, &request); err != nil || request.Token == "" {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	digest := sha256.Sum256([]byte(request.Token))

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "authorization unavailable")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	var invocation Invocation
	var expiresAt time.Time
	err = tx.QueryRow(r.Context(), `
		SELECT call_id, agent_id, task_id, tool_name, operation, expires_at
		FROM tool_invocation_tokens
		WHERE token_hash = $1
		  AND consumed_at IS NULL
		  AND expires_at > NOW()
		FOR UPDATE
	`, digest[:]).Scan(
		&invocation.CallID, &invocation.AgentID, &invocation.TaskID,
		&invocation.ToolName, &invocation.Operation, &expiresAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusUnauthorized, "invalid or expired token")
		return
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "authorization unavailable")
		return
	}
	if err := h.verifier.Verify(r.Context(), tx, invocation); err != nil {
		writeError(w, http.StatusForbidden, "invocation is no longer authorized")
		return
	}

	tag, err := tx.Exec(r.Context(), `
		UPDATE tool_invocation_tokens
		SET consumed_at = NOW()
		WHERE token_hash = $1 AND consumed_at IS NULL AND expires_at > NOW()
	`, digest[:])
	if err != nil || tag.RowsAffected() != 1 {
		writeError(w, http.StatusUnauthorized, "invalid or expired token")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusServiceUnavailable, "authorization unavailable")
		return
	}

	writeJSON(w, http.StatusOK, invocation)
}

func validInvocation(invocation Invocation) bool {
	return invocation.CallID != "" &&
		invocation.AgentID != "" &&
		invocation.TaskID != "" &&
		invocation.ToolName != "" &&
		invocation.Operation != "" &&
		len(invocation.ToolName) <= 128 &&
		len(invocation.Operation) <= 128 &&
		!strings.ContainsAny(invocation.ToolName+invocation.Operation, "\r\n")
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestSize)
	defer r.Body.Close()

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return errors.New("request must contain one JSON value")
	}
	return nil
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}