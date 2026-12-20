package challenges

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/integrations/reloop"
	"github.com/kegryn/kegryn/server/internal/platform/email"
)

const challengeTTL = 5 * time.Minute

type Service struct {
	key []byte
	now func() time.Time
}

// key must be a dedicated, randomly generated secret of at least 32 bytes.
func NewService(key []byte) (*Service, error) {
	if len(key) < 32 {
		return nil, fmt.Errorf("challenge HMAC key must be at least 32 bytes")
	}
	return &Service{
		key: append([]byte(nil), key...),
		now: time.Now,
	}, nil
}

// Issue creates challenge material. The returned code is for delivery only;
// it must not be logged or persisted in plaintext.
func (s *Service) Issue(flowID string, flowVersion int64, purpose Purpose) (Challenge, string, error) {
	if !validFlowID(flowID) || flowVersion < 1 || !purpose.valid() {
		return Challenge{}, "", ErrInvalidChallenge
	}
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return Challenge{}, "", err
	}
	number, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return Challenge{}, "", err
	}
	code := fmt.Sprintf("%06d", number.Int64())
	now := s.now().UTC()
	c := Challenge{
		ID:          hex.EncodeToString(id),
		FlowID:      flowID,
		FlowVersion: flowVersion,
		Purpose:     purpose,
		Version:     1,
		CreatedAt:   now,
		ExpiresAt:   now.Add(challengeTTL),
	}
	c.Digest = s.digest(c, code)
	return c, code, nil
}

// Check computes a candidate update, not a durable verification. A caller
// must atomically persist it with a version check, including failed attempts,
// and confirm the flow version is current before accepting successful proof.
// This primitive must not be exposed directly as an authentication endpoint.
func (s *Service) Check(
	c Challenge,
	flowID string,
	flowVersion int64,
	purpose Purpose,
	code string,
) (Challenge, error) {
	if c.ID == "" || c.Version < 1 || !validFlowID(flowID) ||
		!purpose.valid() || c.FlowID != flowID ||
		c.FlowVersion != flowVersion || c.Purpose != purpose ||
		c.Attempts < 0 {
		return c, ErrInvalidChallenge
	}
	now := s.now().UTC()
	if c.ConsumedAt != nil {
		return c, ErrConsumed
	}
	if !now.Before(c.ExpiresAt) {
		return c, ErrExpired
	}
	if c.Attempts >= MaxAttempts {
		return c, ErrAttemptsExhausted
	}
	c.Attempts++
	c.Version++
	if !validCode(code) {
		return c, ErrInvalidCode
	}
	expected := s.digest(c, code)
	if !hmac.Equal(c.Digest[:], expected[:]) {
		return c, ErrInvalidCode
	}
	c.ConsumedAt = &now
	return c, nil
}

func (s *Service) digest(c Challenge, code string) [32]byte {
	mac := hmac.New(sha256.New, s.key)
	fmt.Fprintf(mac, "kegryn:auth-challenge:v1\x00%s\x00%s\x00%d\x00%s\x00%s",
		c.ID, c.FlowID, c.FlowVersion, c.Purpose, code)
	var digest [32]byte
	copy(digest[:], mac.Sum(nil))
	return digest
}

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

// Deliver sends the code synchronously after commit. Never put plaintext codes in the outbox.
func Deliver(ctx context.Context, q *sqlc.Queries, mail *reloop.Client, d Delivery, code string) error {
	send, stop := context.WithDeadline(ctx, d.ExpiresAt)
	err := sendCode(send, mail, d.Recipient, d.Purpose, code)
	stop()

	// Record provider acceptance even when the browser disconnected during the send.
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	updated, recordErr := q.RecordChallengeDelivery(finish, sqlc.RecordChallengeDeliveryParams{
		TokenHash:   d.TokenHash,
		FlowVersion: d.Version,
		Accepted:    err == nil,
	})
	if recordErr != nil {
		return recordErr
	}
	if updated == 0 {
		return ErrSuperseded
	}
	if err != nil {
		return ErrDelivery
	}
	return nil
}

func sendCode(
	ctx context.Context,
	mail *reloop.Client,
	recipient string,
	purpose Purpose,
	code string,
) error {
	var name, subject string
	switch purpose {
	case PurposeEmailLogin:
		name, subject = email.TemplateLoginCode, "Your Kegryn sign-in code"
	case PurposeEmailChange:
		name, subject = email.TemplateVerifyEmail, "Verify your new Kegryn email address"
	case PurposeEmailVerification:
		name, subject = email.TemplateVerifyEmail, "Verify your email address"
	case PurposePasswordRecovery:
		name, subject = email.TemplateRecoveryCode, "Your Kegryn password reset code"
	default:
		return ErrInvalidChallenge
	}
	html, err := email.NewRenderer().VerificationCode(name, code)
	if err != nil {
		return err
	}
	_, err = mail.Send(ctx, recipient, subject, html)
	return err
}
