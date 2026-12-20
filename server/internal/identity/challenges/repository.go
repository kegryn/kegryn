package challenges

import (
	"context"
	"encoding/hex"

	"github.com/google/uuid"
	"github.com/kegryn/kegryn/server/internal/database/pgconv"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

func compact(id uuid.UUID) string {
	return hex.EncodeToString(id[:])
}

func (k Keys) Create(ctx context.Context, q *sqlc.Queries, f sqlc.AuthFlow, p Purpose) (string, error) {
	c, code, err := k.services[k.active].Issue(compact(f.ID), f.Version, p)
	if err != nil {
		return "", err
	}
	if c.ExpiresAt.After(f.ExpiresAt.Time) {
		c.ExpiresAt = f.ExpiresAt.Time
	}
	_, err = q.CreateAuthChallenge(
		ctx,
		sqlc.CreateAuthChallengeParams{
			ID:          uuid.MustParse(c.ID),
			FlowID:      f.ID,
			FlowVersion: f.Version,
			Purpose:     string(p),
			CodeDigest:  c.Digest[:],
			KeyID:       k.active,
			MaxAttempts: MaxAttempts,
			ExpiresAt:   pgconv.TimeToTimestamptz(c.ExpiresAt),
		},
	)
	return code, err
}

// A false result without a storage error must still be committed.
func (k Keys) Verify(
	ctx context.Context,
	q *sqlc.Queries,
	f sqlc.AuthFlow,
	code string,
) (Purpose, bool, error) {
	r, err := q.LockActiveAuthChallenge(
		ctx,
		sqlc.LockActiveAuthChallengeParams{
			FlowID:      f.ID,
			FlowVersion: f.Version,
		},
	)
	if err != nil {
		return "", false, err
	}
	s := k.services[r.KeyID]
	if s == nil {
		return "", false, ErrInvalidChallenge
	}
	c := Challenge{
		ID:          compact(r.ID),
		FlowID:      compact(f.ID),
		FlowVersion: f.Version,
		Purpose:     Purpose(r.Purpose),
		Version:     r.Version,
		Attempts:    int(r.Attempts),
		ExpiresAt:   r.ExpiresAt.Time,
		Digest:      [32]byte(r.CodeDigest),
	}
	_, checkErr := s.Check(c, c.FlowID, f.Version, c.Purpose, code)
	_, err = q.RecordAuthChallengeAttempt(
		ctx,
		sqlc.RecordAuthChallengeAttemptParams{
			ID:              r.ID,
			ExpectedVersion: r.Version,
			Verified:        checkErr == nil,
		},
	)
	return c.Purpose, checkErr == nil, err
}
