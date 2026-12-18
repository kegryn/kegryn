package email

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/integrations/reloop"
	"github.com/kegryn/kegryn/server/internal/observability"
	"github.com/kegryn/kegryn/server/internal/observability/metrics"
	"github.com/kegryn/kegryn/server/internal/security/encryption"
)

type DeliveryJob struct {
	repository *Repository
	cipher     *encryption.Cipher
	renderer   *Renderer
	client     *reloop.Client
}

func NewDeliveryJob(
	repository *Repository,
	cipher *encryption.Cipher,
	client *reloop.Client,
) *DeliveryJob {
	return &DeliveryJob{
		repository: repository,
		cipher:     cipher,
		renderer:   NewRenderer(),
		client:     client,
	}
}

func (j *DeliveryJob) Run(ctx context.Context) error {
	for ctx.Err() == nil {
		lease := uuid.New()
		d, err := j.repository.Claim(ctx, lease)
		if errors.Is(err, pgx.ErrNoRows) {
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(time.Second):
				continue
			}
		}
		if err == nil {
			err = j.deliver(ctx, d, lease)
		}
		if err != nil && ctx.Err() == nil {
			return err
		}
	}
	return nil
}

func (j *DeliveryJob) deliver(ctx context.Context, d Delivery, lease uuid.UUID) (jobErr error) {
	ctx, end := observability.StartJob(ctx, "email_delivery")
	outcome := "failed"
	defer func() {
		if jobErr != nil {
			outcome = "storage_error"
		}
		metrics.RecordDelivery(ctx, "email", outcome)
		end(jobErr)
	}()

	plaintext, err := j.cipher.DecryptForScope("email:"+d.ID.String(), d.Payload)
	var payload deliveryPayload
	if err != nil || json.Unmarshal([]byte(plaintext), &payload) != nil ||
		payload.Recipient != d.To || payload.Template != d.Template || !requiredText(payload.Subject) {
		return j.repository.Fail(ctx, d, lease, "invalid_payload", true)
	}
	// The encrypted expiry also bounds the send if queue metadata changes.
	if payload.ExpiresAt.Before(d.ExpiresAt) {
		d.ExpiresAt = payload.ExpiresAt
	}
	html, err := j.renderer.Render(d.Template, payload.Data)
	if err != nil {
		return j.repository.Fail(ctx, d, lease, "invalid_template", true)
	}
	// Reserve enough of the 60-second lease for the provider and completion.
	deadline := time.Now().Add(25 * time.Second)
	if d.ExpiresAt.Before(deadline) {
		deadline = d.ExpiresAt
	}
	sendCtx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	ready, err := j.repository.Ready(ctx, d.ID, lease)
	if err != nil || !ready {
		outcome = "skipped"
		return err
	}
	if !time.Now().Before(d.ExpiresAt) {
		outcome = "expired"
		return j.repository.Fail(ctx, d, lease, "expired", true)
	}
	if sendCtx.Err() != nil {
		outcome = "skipped"
		return nil
	}
	id, err := j.client.Send(sendCtx, d.To, payload.Subject, html)
	if err != nil {
		permanent := errors.Is(err, reloop.ErrRejected)
		if !permanent && d.Attempts < maxAttempts {
			outcome = "retry"
		}
		return j.repository.Fail(ctx, d, lease, "provider_error", permanent)
	}
	// Finish recording an accepted send even if shutdown just began.
	finish, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer stop()
	// Retry only the fenced database write after provider acceptance.
	completed, err := j.repository.Complete(finish, d.ID, lease, id)
	for delay := 100 * time.Millisecond; err != nil && delay <= time.Second; delay *= 2 {
		select {
		case <-finish.Done():
			return err
		case <-time.After(delay):
			completed, err = j.repository.Complete(finish, d.ID, lease, id)
		}
	}
	outcome = "sent"
	if !completed {
		outcome = "accepted_after_lease_loss"
	}
	return err
}
