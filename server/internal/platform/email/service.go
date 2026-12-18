package email

import (
	"context"
	"encoding/json"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/pgconv"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/security/encryption"
)

type Service struct {
	console  string
	cipher   *encryption.Cipher
	renderer *Renderer
}

func NewService(cipher *encryption.Cipher, console string) *Service {
	return &Service{
		cipher:   cipher,
		console:  console,
		renderer: NewRenderer(),
	}
}

func (s *Service) ConsoleURL() string { return s.console }

// QueueTx must use the same transaction as the business mutation.
func (s *Service) QueueTx(ctx context.Context, tx pgx.Tx, req Request) (uuid.UUID, error) {
	if tx == nil {
		return uuid.Nil, fmt.Errorf("missing email transaction")
	}
	return s.queue(ctx, sqlc.New(tx), req)
}

// queue shares the caller's transaction with the encrypted delivery.
func (s *Service) queue(ctx context.Context, q *sqlc.Queries, req Request) (uuid.UUID, error) {
	if s == nil || s.cipher == nil || q == nil {
		return uuid.Nil, fmt.Errorf("email delivery is not configured")
	}

	now := time.Now().UTC()
	if req.Data.DetectedAt == nil {
		req.Data.DetectedAt = &now
	}
	if req.Data.ExpiresAt.IsZero() {
		req.Data.ExpiresAt = now.Add(24 * time.Hour)
	}
	if req.Data.ConsoleURL == "" {
		req.Data.ConsoleURL = s.console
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

// QueueTo uses the transaction that performed the account change.
func (s *Service) QueueTo(ctx context.Context, q *sqlc.Queries, to, template string, data Data) error {
	if s == nil {
		return nil
	}
	_, err := s.queue(ctx, q, Request{To: to, Template: template, Data: data})
	return err
}

func (s *Service) QueueOwners(ctx context.Context, q *sqlc.Queries, org uuid.UUID, template string, data Data) error {
	return s.QueueRecipients(
		ctx,
		q,
		sqlc.ListEmailRecipientsParams{OrganizationID: org, OwnerOnly: true},
		Request{Template: template, Data: data},
	)
}

// QueueRecipients resolves active, verified recipients before the transaction commits.
func (s *Service) QueueRecipients(
	ctx context.Context,
	q *sqlc.Queries,
	filter sqlc.ListEmailRecipientsParams,
	req Request,
) error {
	if s == nil {
		return nil
	}
	recipients, err := q.ListEmailRecipients(ctx, filter)
	if err != nil {
		return err
	}
	for _, r := range recipients {
		req.To = r.Email
		req.Data.Organization = strings.Join(strings.Fields(r.Organization), " ")
		if req.Data.Organization == "" {
			req.Data.Organization = "Your organization"
		}
		if _, err := s.queue(ctx, q, req); err != nil {
			return err
		}
	}
	return nil
}
