package email

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"strings"
	texttemplate "text/template"
	"time"
)

//go:embed templates/*.html templates/*.txt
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

	return renderMessage(r.templates, name, values)
}

func formatEventTime(value *time.Time) string {
	if value == nil || value.IsZero() {
		return ""
	}
	return value.UTC().Format("15:04 UTC on 02 Jan 2006")
}

func renderMessage(source fs.FS, name string, values any) (Message, error) {
	if !templateNamePattern.MatchString(name) {
		return Message{}, fmt.Errorf("invalid template name")
	}

	htmlSource, err := fs.ReadFile(source, "templates/"+name+".html")
	if err != nil {
		return Message{}, fmt.Errorf("read email HTML template: %w", err)
	}

	textSource, err := fs.ReadFile(source, "templates/"+name+".txt")
	if err != nil {
		return Message{}, fmt.Errorf("read email text template: %w", err)
	}

	subjectTemplate, err := texttemplate.New(name).Option("missingkey=error").Parse(string(htmlSource))
	if err != nil {
		return Message{}, fmt.Errorf("parse email subject: %w", err)
	}

	bodyTemplate, err := template.New(name).Option("missingkey=error").Parse(string(htmlSource))
	if err != nil {
		return Message{}, fmt.Errorf("parse email HTML: %w", err)
	}

	plainTemplate, err := texttemplate.New(name).Option("missingkey=error").Parse(string(textSource))
	if err != nil {
		return Message{}, fmt.Errorf("parse email text: %w", err)
	}

	var subject bytes.Buffer
	if err := subjectTemplate.ExecuteTemplate(&subject, "subject", values); err != nil {
		return Message{}, fmt.Errorf("render email subject: %w", err)
	}

	subjectValue := strings.TrimSpace(subject.String())
	if subjectValue == "" || strings.ContainsAny(subject.String(), "\r\n\x00") {
		return Message{}, fmt.Errorf("invalid email subject")
	}

	var body bytes.Buffer
	if err := bodyTemplate.ExecuteTemplate(&body, "body", values); err != nil {
		return Message{}, fmt.Errorf("render email HTML: %w", err)
	}

	var plain bytes.Buffer
	if err := plainTemplate.Execute(&plain, values); err != nil {
		return Message{}, fmt.Errorf("render email text: %w", err)
	}

	if strings.Contains(body.String(), "#ZgotmplZ") {
		return Message{}, fmt.Errorf("unsafe email HTML context")
	}

	if strings.TrimSpace(body.String()) == "" || strings.TrimSpace(plain.String()) == "" {
		return Message{}, fmt.Errorf("empty email body")
	}

	return Message{
		Subject: subjectValue,
		HTML:    body.String(),
		Text:    plain.String(),
	}, nil
}
