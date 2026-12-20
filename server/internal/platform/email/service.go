package email

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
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

func (s *Service) ConsoleURL() string {
	return s.console
}

// QueueOrganizationTx resolves the active organization's notification address in the caller's transaction.
func (s *Service) QueueOrganizationTx(ctx context.Context, tx pgx.Tx, id uuid.UUID, req Request) error {
	org, err := sqlc.New(tx).GetOrganizationByID(ctx, sqlc.GetOrganizationByIDParams{ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	req.To = org.Email
	req.Data.Organization = org.Name
	_, err = s.QueueTx(ctx, tx, req)
	return err
}

// QueueTx must use the same transaction as the business mutation.
func (s *Service) QueueTx(ctx context.Context, tx pgx.Tx, req Request) (uuid.UUID, error) {
	if s == nil || s.cipher == nil || tx == nil {
		return uuid.Nil, fmt.Errorf("email delivery is not configured")
	}
	address, err := mail.ParseAddress(req.To)
	if err != nil || address.Address != req.To {
		return uuid.Nil, fmt.Errorf("invalid email recipient")
	}

	if !requiredText(req.Subject) {
		return uuid.Nil, fmt.Errorf("invalid email subject")
	}

	now := time.Now().UTC()
	if req.Data.ExpiresAt.IsZero() {
		req.Data.ExpiresAt = now.Add(24 * time.Hour)
	}
	if !req.Data.ExpiresAt.After(now) {
		return uuid.Nil, fmt.Errorf("email has expired")
	}

	if req.Data.Organization != "" {
		req.Data.Organization = strings.Join(strings.Fields(req.Data.Organization), " ")
		if req.Data.Organization == "" {
			req.Data.Organization = "Your organization"
		}
	}
	if _, err := s.renderer.Render(req.Template, req.Data); err != nil {
		return uuid.Nil, err
	}

	data, err := json.Marshal(deliveryPayload{
		Recipient: req.To,
		Template:  req.Template,
		Subject:   req.Subject,
		Data:      req.Data,
	})
	if err != nil {
		return uuid.Nil, err
	}

	id := uuid.New()
	payload, err := s.cipher.EncryptForScope("email:"+id.String(), string(data))
	if err != nil {
		return uuid.Nil, err
	}

	err = sqlc.New(tx).CreateEmailDelivery(ctx, sqlc.CreateEmailDeliveryParams{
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

//go:embed templates/*.html
var templates embed.FS

type Renderer struct {
	templates fs.FS
}

func NewRenderer() *Renderer {
	return &Renderer{templates: templates}
}

func (r *Renderer) Render(name string, data Data) (string, error) {
	if err := validateData(name, data); err != nil {
		return "", err
	}

	values := struct {
		Data
		Amount     string
		Expiry     string
		DeletedAt  string
		DetectedAt string
		DisabledAt string
	}{
		Data:       data,
		Amount:     formatUSD(data.AmountMicros),
		Expiry:     data.ExpiresAt.UTC().Format("15:04 UTC on 02 Jan 2006"),
		DeletedAt:  formatEventTime(data.DeletedAt),
		DetectedAt: formatEventTime(data.DetectedAt),
		DisabledAt: formatEventTime(data.DisabledAt),
	}

	return r.render(name, values)
}

func formatEventTime(value *time.Time) string {
	if value == nil || value.IsZero() {
		return ""
	}
	return value.UTC().Format("15:04 UTC on 02 Jan 2006")
}

func (r *Renderer) render(name string, values any) (string, error) {
	if !templateNamePattern.MatchString(name) {
		return "", fmt.Errorf("invalid template name")
	}

	htmlSource, err := fs.ReadFile(r.templates, "templates/"+name+".html")
	if err != nil {
		return "", fmt.Errorf("read email HTML template: %w", err)
	}

	bodyTemplate, err := template.New(name).Option("missingkey=error").Parse(string(htmlSource))
	if err != nil {
		return "", fmt.Errorf("parse email HTML: %w", err)
	}

	var body bytes.Buffer
	if err := bodyTemplate.Execute(&body, values); err != nil {
		return "", fmt.Errorf("render email HTML: %w", err)
	}

	html := body.String()
	if strings.Contains(html, "#ZgotmplZ") {
		return "", fmt.Errorf("unsafe email HTML context")
	}

	if strings.TrimSpace(html) == "" {
		return "", fmt.Errorf("empty email body")
	}

	return html, nil
}

// Keep fractional credits exact down to one microdollar.
func formatUSD(micros *int64) string {
	if micros == nil {
		return ""
	}
	fraction := fmt.Sprintf("%06d", *micros%1_000_000)
	return fmt.Sprintf("$%d.%s%s", *micros/1_000_000, fraction[:2], strings.TrimRight(fraction[2:], "0"))
}

func (r *Renderer) VerificationCode(name, code string) (string, error) {
	switch name {
	case TemplateVerifyEmail, TemplateLoginCode, TemplateRecoveryCode:
		if len(code) != 6 || strings.Trim(code, "0123456789") != "" {
			return "", fmt.Errorf("invalid verification code")
		}
		return r.render(name, struct{ Code string }{code})
	default:
		return "", fmt.Errorf("unsupported verification template")
	}
}
