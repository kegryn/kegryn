package knowledge

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	natsintegration "github.com/kegryn/kegryn/server/internal/integrations/nats"
	"github.com/nats-io/nats.go/jetstream"
)

const indexConsumerName = "knowledge-index"

type Consumer struct {
	nats *natsintegration.Client
	job  *IndexJob
}

func NewConsumer(client *natsintegration.Client, job *IndexJob) *Consumer {
	return &Consumer{nats: client, job: job}
}

func (c *Consumer) Run(ctx context.Context) error {
	consumer, err := c.nats.CreateOrUpdateConsumer(
		ctx,
		natsintegration.JobsStreamName,
		jetstream.ConsumerConfig{
			Durable:       indexConsumerName,
			FilterSubject: natsintegration.JobsSubjectPrefix + "knowledge.index",
			AckPolicy:     jetstream.AckExplicitPolicy,
			AckWait:       130 * time.Second,
			MaxAckPending: 8,
		},
	)
	if err != nil {
		return err
	}

	return c.nats.Consume(
		ctx,
		consumer,
		func(ctx context.Context, msg jetstream.Msg) (natsintegration.AckAction, error) {
			var payload struct {
				RevisionID uuid.UUID `json:"revision_id"`
			}
			if err := json.Unmarshal(msg.Data(), &payload); err != nil || payload.RevisionID == uuid.Nil {
				return natsintegration.Term, errors.New("invalid knowledge index job")
			}
			metadata, err := msg.Metadata()
			if err != nil {
				return natsintegration.InProgress, err
			}
			jobCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
			defer cancel()
			done, err := c.job.run(jobCtx, payload.RevisionID, metadata.NumDelivered >= 5)
			if !done {
				// Leave the message pending so JetStream retries after AckWait.
				return natsintegration.InProgress, err
			}
			return natsintegration.Ack, err
		},
		jetstream.PullMaxMessages(1),
	)
}
