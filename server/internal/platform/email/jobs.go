package email

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/integrations/reloop"
	"github.com/kegryn/kegryn/server/internal/security/encryption"
)

type deliveryStore interface {
	Claim(context.Context, uuid.UUID) (Delivery, error)
	Ready(context.Context, uuid.UUID, uuid.UUID) (bool, error)
	Complete(context.Context, uuid.UUID, uuid.UUID, string) error
	Fail(context.Context, Delivery, uuid.UUID, string, bool) error
}

type DeliveryJob struct {
	store    deliveryStore
	cipher   *encryption.Cipher
	renderer *Renderer
	send     func(context.Context, string, string, string, string) (string, error)
}

func NewDeliveryJob(repo *Repository, cipher *encryption.Cipher, client *reloop.Client) *DeliveryJob {
	return &DeliveryJob{
		store:    repo,
		cipher:   cipher,
		renderer: NewRenderer(),
		send:     client.Send,
	}
}

func (j *DeliveryJob) Run(ctx context.Context) error {
	for ctx.Err() == nil {
		lease := uuid.New()
		d, err := j.store.Claim(ctx, lease)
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

func (j *DeliveryJob) deliver(ctx context.Context, d Delivery, lease uuid.UUID) error {
	payload, err := j.cipher.DecryptForScope("email:"+d.ID.String(), d.Payload)
	var data Data
	if err != nil || json.Unmarshal([]byte(payload), &data) != nil {
		return j.store.Fail(ctx, d, lease, "invalid_payload", true)
	}
	msg, err := j.renderer.Render(d.Template, data)
	if err != nil {
		return j.store.Fail(ctx, d, lease, "invalid_template", true)
	}
	ready, err := j.store.Ready(ctx, d.ID, lease)
	if err != nil || !ready {
		return err
	}
	sendCtx, cancel := context.WithDeadline(ctx, d.ExpiresAt)
	defer cancel()
	if sendCtx.Err() != nil {
		return nil
	}
	id, err := j.send(sendCtx, d.To, msg.Subject, msg.HTML, msg.Text)
	if err != nil {
		return j.store.Fail(ctx, d, lease, "provider_error", errors.Is(err, reloop.ErrRejected))
	}
	// Finish recording an accepted send even if shutdown just began.
	finish, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer stop()
	return j.store.Complete(finish, d.ID, lease, id)
}
