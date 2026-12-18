package email

import (
	"context"
	"encoding/json"
	"fmt"
	"net/mail"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/pgconv"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/security/encryption"
)

type Service struct {
	cipher   *encryption.Cipher
	renderer *Renderer
}

func NewService(cipher *encryption.Cipher) *Service {
	return &Service{
		cipher:   cipher,
		renderer: NewRenderer(),
	}
}

// QueueTx must use the same transaction as the business mutation.
func (s *Service) QueueTx(ctx context.Context, tx pgx.Tx, req Request) (uuid.UUID, error) {
	if tx == nil {
		return uuid.Nil, fmt.Errorf("missing email transaction")
	}
	return s.QueueWithQueries(ctx, sqlc.New(tx), req)
}

// QueueWithQueries shares the caller's transaction with the encrypted delivery.
func (s *Service) QueueWithQueries(ctx context.Context, q *sqlc.Queries, req Request) (uuid.UUID, error) {
	if s == nil || s.cipher == nil || q == nil {
		return uuid.Nil, fmt.Errorf("email delivery is not configured")
	}

	address, err := mail.ParseAddress(req.To)
	if err != nil || address.Address != req.To {
		return uuid.Nil, fmt.Errorf("invalid email recipient")
	}

	if req.Subject == "" {
		req.Subject = subjects[req.Template]
	}
	if !requiredText(req.Subject) {
		return uuid.Nil, fmt.Errorf("invalid email subject")
	}

	if !req.Data.ExpiresAt.After(time.Now()) {
		return uuid.Nil, fmt.Errorf("email has expired")
	}

	if _, err := s.renderer.Render(req.Template, req.Data); err != nil {
		return uuid.Nil, err
	}

	data, err := json.Marshal(deliveryPayload{Subject: req.Subject, Data: req.Data})
	if err != nil {
		return uuid.Nil, err
	}

	id := uuid.New()
	payload, err := s.cipher.EncryptForScope("email:"+id.String(), string(data))
	if err != nil {
		return uuid.Nil, err
	}

	err = q.CreateEmailDelivery(ctx, sqlc.CreateEmailDeliveryParams{
		ID:              id,
		Recipient:       req.To,
		Template:        req.Template,
		EncryptedData:   &payload,
		CancellationKey: req.CancellationKey,
		ExpiresAt:       pgconv.NullableTimestamptz(&req.Data.ExpiresAt),
	})

	return id, err
}

// CancelTx cancels jobs belonging to the caller's opaque business reference.
func (s *Service) CancelTx(ctx context.Context, tx pgx.Tx, key string) error {
	return sqlc.New(tx).CancelEmailDeliveries(ctx, sqlc.CancelEmailDeliveriesParams{CancellationKey: &key})
}
