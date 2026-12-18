package email

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/kegryn/kegryn/server/internal/database/testdb"
	"github.com/kegryn/kegryn/server/internal/security/encryption"
)

type transientMailer struct {
	t     *testing.T
	calls int
}

func (m *transientMailer) Send(_ context.Context, to, subject, html, text string) (string, error) {
	if to != "user@example.com" || subject != "Welcome to Kegryn" ||
		!strings.Contains(html, "https://console.example.com") ||
		!strings.Contains(text, "https://console.example.com") {
		m.t.Fatal("unexpected welcome message")
	}
	m.calls++
	if m.calls == 1 {
		return "", errors.New("temporary outage")
	}
	return "accepted", nil
}

func TestTransactionalRetry(t *testing.T) {
	ctx := t.Context()
	db := testdb.Fresh(t, "../../../migrations")
	cipher, err := encryption.New(strings.Repeat("A", 43))
	if err != nil {
		t.Fatal(err)
	}
	queue := NewService(cipher)
	repo := NewRepository(db)
	mailer := &transientMailer{t: t}
	job := NewDeliveryJob(repo, cipher, mailer)
	enqueue := func(tx pgx.Tx) error {
		_, err := queue.QueueTx(
			ctx,
			tx,
			Request{
				To:       "user@example.com",
				Template: TemplateWelcome,
				Data:     Data{ConsoleURL: "https://console.example.com", ExpiresAt: time.Now().Add(time.Hour)},
			},
		)
		return err
	}
	rollback := errors.New("rollback")
	if err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if err := enqueue(tx); err != nil {
			return err
		}
		return rollback
	}); !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	if _, err := repo.Claim(ctx, uuid.New()); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("rolled back mail was visible", err)
	}
	if err := pgx.BeginFunc(ctx, db, enqueue); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 2; i++ {
		lease := uuid.New()
		d, err := repo.Claim(ctx, lease)
		if err != nil || d.Attempts != i || strings.Contains(d.Payload, "console.example.com") {
			t.Fatal("invalid claim", err)
		}
		if err := job.deliver(ctx, d, lease); err != nil {
			t.Fatal(err)
		}
		if i == 1 {
			if _, err := db.Exec(
				ctx,
				"UPDATE email_deliveries SET available_at=now() WHERE status='pending' AND encrypted_data IS NOT NULL",
			); err != nil {
				t.Fatal(err)
			}
		}
	}
	var sent bool
	err = db.QueryRow(ctx, "SELECT status='sent' AND encrypted_data IS NULL AND provider_message_id='accepted' FROM email_deliveries").
		Scan(&sent)
	if err != nil || !sent || mailer.calls != 2 {
		t.Fatal("delivery completion failed", err)
	}
}
