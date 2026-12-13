package email

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"strings"
	"time"
)

//go:embed templates/*.html
var templates embed.FS

type Renderer struct {
	templates fs.FS
}

func NewRenderer() *Renderer {
	return &Renderer{templates: templates}
}

func (r *Renderer) Render(name string, data Data) (Message, error) {
	if err := validateData(name, data); err != nil {
		return Message{}, err
	}

	values := struct {
		Data
		Expiry     string
		DeletedAt  string
		DetectedAt string
		DisabledAt string
	}{
		Data:       data,
		Expiry:     data.ExpiresAt.UTC().Format("15:04 UTC on 02 Jan 2006"),
		DeletedAt:  formatEventTime(data.DeletedAt),
		DetectedAt: formatEventTime(data.DetectedAt),
		DisabledAt: formatEventTime(data.DisabledAt),
	}

	return renderMessage(r.templates, name, subjectFor(name, data), values)
}

func subjectFor(name string, data Data) string {
	switch name {
	case TemplateAccountDeletion:
		return "Account deletion confirmed"
	case TemplateOrganizationInvitation:
		return "You’re invited to join " + data.Organization + " on Kegryn"
	case TemplateRuntimeUnavailable:
		return "Runtime unavailable"
	case TemplateSecurityAlert:
		return "Security alert"
	case TemplateStorageUnavailable:
		return "Storage integration unavailable"
	case TemplateWebhookDisabled:
		return "Webhook endpoint disabled"
	default:
		return ""
	}
}

func formatEventTime(value *time.Time) string {
	if value == nil || value.IsZero() {
		return ""
	}
	return value.UTC().Format("15:04 UTC on 02 Jan 2006")
}

func renderMessage(source fs.FS, name, subject string, values any) (Message, error) {
	if !templateNamePattern.MatchString(name) {
		return Message{}, fmt.Errorf("invalid template name")
	}

	htmlSource, err := fs.ReadFile(source, "templates/"+name+".html")
	if err != nil {
		return Message{}, fmt.Errorf("read email HTML template: %w", err)
	}

	bodyTemplate, err := template.New(name).Option("missingkey=error").Parse(string(htmlSource))
	if err != nil {
		return Message{}, fmt.Errorf("parse email HTML: %w", err)
	}

	if strings.TrimSpace(subject) == "" || strings.ContainsAny(subject, "\r\n\x00") {
		return Message{}, fmt.Errorf("invalid email subject")
	}

	var body bytes.Buffer
	if err := bodyTemplate.Execute(&body, values); err != nil {
		return Message{}, fmt.Errorf("render email HTML: %w", err)
	}

	if strings.Contains(body.String(), "#ZgotmplZ") {
		return Message{}, fmt.Errorf("unsafe email HTML context")
	}

	if strings.TrimSpace(body.String()) == "" {
		return Message{}, fmt.Errorf("empty email body")
	}

	return Message{
		Subject: subject,
		HTML:    body.String(),
	}, nil
}
