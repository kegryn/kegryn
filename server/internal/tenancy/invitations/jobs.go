package invitations

import (
	"context"
	"fmt"
)

type Jobs struct {
	repository *Repository
}

func NewJobs(repository *Repository) *Jobs {
	return &Jobs{repository: repository}
}

func (j *Jobs) Expire(ctx context.Context, limit int) (int64, error) {
	if j == nil || j.repository == nil {
		return 0, ErrUnavailable
	}

	expired, err := j.repository.Expire(ctx, limit)
	if err != nil {
		return 0, fmt.Errorf("invitation jobs: expire pending invitations: %w", err)
	}

	return expired, nil
}
