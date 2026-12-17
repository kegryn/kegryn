package challenges

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/identity/sessions"
)

// The first key signs new challenges. Older keys remain verification-only.
type Keys struct {
	active   string
	services map[string]*Service
}

func NewKeys(config string) (Keys, error) {
	k := Keys{services: map[string]*Service{}}
	for _, raw := range strings.Split(config, ",") {
		b, err := hex.DecodeString(strings.TrimSpace(raw))
		if err != nil {
			return Keys{}, ErrInvalidChallenge
		}
		s, err := NewService(b)
		if err != nil {
			return Keys{}, err
		}
		sum := sha256.Sum256(b)
		id := hex.EncodeToString(sum[:16])
		if k.active == "" {
			k.active = id
		}
		k.services[id] = s
	}
	return k, nil
}

func compact(id uuid.UUID) string { return hex.EncodeToString(id[:]) }

func (k Keys) Create(ctx context.Context, q *sqlc.Queries, f sqlc.AuthFlow, p Purpose) (string, error) {
	c, code, e := k.services[k.active].Issue(compact(f.ID), f.Version, p)
	if e != nil {
		return "", e
	}
	if c.ExpiresAt.After(f.ExpiresAt.Time) {
		c.ExpiresAt = f.ExpiresAt.Time
	}
	_, e = q.CreateAuthChallenge(ctx, sqlc.CreateAuthChallengeParams{ID: uuid.MustParse(c.ID), FlowID: f.ID, FlowVersion: f.Version, Purpose: string(p), CodeDigest: c.Digest[:], KeyID: k.active, MaxAttempts: MaxAttempts, ExpiresAt: sessions.Timestamp(c.ExpiresAt)})
	return code, e
}

// A false result without a storage error must still be committed.
func (k Keys) Verify(ctx context.Context, q *sqlc.Queries, f sqlc.AuthFlow, code string) (Purpose, bool, error) {
	r, e := q.LockActiveAuthChallenge(ctx, sqlc.LockActiveAuthChallengeParams{FlowID: f.ID, FlowVersion: f.Version})
	if e != nil {
		return "", false, e
	}
	s := k.services[r.KeyID]
	if s == nil {
		return "", false, ErrInvalidChallenge
	}
	c := Challenge{ID: compact(r.ID), FlowID: compact(f.ID), FlowVersion: f.Version, Purpose: Purpose(r.Purpose), Version: r.Version, Attempts: int(r.Attempts), ExpiresAt: r.ExpiresAt.Time, Digest: [32]byte(r.CodeDigest)}
	_, err := s.Check(c, c.FlowID, f.Version, c.Purpose, code)
	_, e = q.RecordAuthChallengeAttempt(ctx, sqlc.RecordAuthChallengeAttemptParams{ID: r.ID, ExpectedVersion: r.Version, Verified: err == nil})
	return c.Purpose, err == nil, e
}
