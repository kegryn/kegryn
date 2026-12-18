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

type sender interface {
	Send(context.Context, string, string, string, string) (string, error)
}

type DeliveryJob struct {
	repository *Repository
	cipher     *encryption.Cipher
	renderer   *Renderer
	client     sender
}

func NewDeliveryJob(
	repository *Repository,
	cipher *encryption.Cipher,
	client sender,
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
	// Older queued records contain only Data. New requests must supply a subject.
	payload := deliveryPayload{Subject: "Kegryn notification"}
	if err != nil || json.Unmarshal([]byte(plaintext), &payload) != nil || !requiredText(payload.Subject) {
		return j.repository.Fail(ctx, d, lease, "invalid_payload", true)
	}
	body, err := j.renderer.Render(d.Template, payload.Data)
	if err != nil {
		return j.repository.Fail(ctx, d, lease, "invalid_template", true)
	}
	ready, err := j.repository.Ready(ctx, d.ID, lease)
	if err != nil || !ready {
		outcome = "skipped"
		return err
	}
	sendCtx, cancel := context.WithDeadline(ctx, d.ExpiresAt)
	defer cancel()
	if sendCtx.Err() != nil {
		outcome = "skipped"
		return nil
	}
	id, err := j.client.Send(sendCtx, d.To, payload.Subject, body.HTML, body.Text)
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
	outcome = "sent"
	return j.repository.Complete(finish, d.ID, lease, id)
}
