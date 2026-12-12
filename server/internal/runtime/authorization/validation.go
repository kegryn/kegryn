package authorization

import (
	"context"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math"
	"strings"

	"github.com/google/uuid"
)

func (r Request) validate() error {
	if r.SessionID == uuid.Nil || r.CallID == uuid.Nil || r.AgentVersionID == uuid.Nil {
		return ErrDenied
	}
	if r.Generation == 0 || r.Generation > math.MaxInt64 {
		return ErrDenied
	}
	if r.ToolName != "call_status" || r.Operation != "read" {
		return ErrDenied
	}
	if strings.TrimSpace(r.TaskID) == "" || len(r.TaskID) > 256 ||
		len(r.ArgumentsDigest) != sha256.Size {
		return ErrDenied
	}
	return nil
}

// Verify authenticates both signatures before decoding the grant.
func (k *Keys) Verify(ctx context.Context, token string) (Claims, error) {
	invalid := errors.New("invalid hybrid signature")
	if len(token) > 8192 || ctx.Err() != nil {
		return Claims{}, invalid
	}
	data, err := base64.RawURLEncoding.Strict().DecodeString(token)
	const split = ed25519.SignatureSize
	end := split + mldsa.MLDSA65().SignatureSize()
	if err != nil || len(data) <= end {
		return Claims{}, invalid
	}
	body := data[end:]
	if !ed25519.Verify(k.ed.Public().(ed25519.PublicKey), body, data[:split]) ||
		mldsa.Verify(k.pq.PublicKey(), body, data[split:end], &mldsa.Options{Context: Audience}) != nil {
		return Claims{}, invalid
	}
	var claims Claims
	if json.Unmarshal(body, &claims) != nil {
		return Claims{}, invalid
	}
	return claims, nil
}
