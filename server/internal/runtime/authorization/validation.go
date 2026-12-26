package authorization

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math"
	"strings"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/observability"
)

func (r Request) validate() error {
	if r.InstanceID == uuid.Nil || r.OrganizationID == uuid.Nil ||
		r.SessionID == uuid.Nil || r.CallID == uuid.Nil || r.AgentID == uuid.Nil {
		return ErrDenied
	}
	if r.Generation == 0 || r.Generation > math.MaxInt64 {
		return ErrDenied
	}
	if len(r.ToolName) == 0 || len(r.ToolName) > 64 || r.Operation != "read" {
		return ErrDenied
	}
	if strings.TrimSpace(r.TaskID) == "" || len(r.TaskID) > 256 ||
		len(r.ArgumentsDigest) != sha256.Size {
		return ErrDenied
	}
	if r.ToolName == "call_status" {
		empty := sha256.Sum256([]byte("{}"))
		if !bytes.Equal(r.ArgumentsDigest, empty[:]) {
			return ErrDenied
		}
	}
	return nil
}

// Verify authenticates both signatures before decoding the grant.
func (k *Keys) Verify(ctx context.Context, token string) (_ Claims, resultErr error) {
	ctx, finish := observability.BeginDecision(ctx, "authorization", "tool_verify", errInvalidSignature)
	defer func() { finish(resultErr) }()

	if len(token) > 8192 || strings.ContainsAny(token, "\r\n") || ctx.Err() != nil {
		return Claims{}, errInvalidSignature
	}
	data, err := base64.RawURLEncoding.Strict().DecodeString(token)
	const split = ed25519.SignatureSize
	end := split + mldsa.MLDSA65().SignatureSize()
	if err != nil || len(data) <= end {
		return Claims{}, errInvalidSignature
	}
	body := data[end:]
	if !ed25519.Verify(k.ed.Public().(ed25519.PublicKey), body, data[:split]) ||
		mldsa.Verify(k.pq.PublicKey(), body, data[split:end], &mldsa.Options{Context: Audience}) != nil {
		return Claims{}, errInvalidSignature
	}
	var claims Claims
	if json.Unmarshal(body, &claims) != nil {
		return Claims{}, errInvalidSignature
	}
	return claims, nil
}
