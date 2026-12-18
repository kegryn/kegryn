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

func (r *Renderer) Render(name string, data Data) (Body, error) {
	if err := validateData(name, data); err != nil {
		return Body{}, err
	}

	values := struct {
		Data
		Amount, Limit, GraceEndsAt string
		Expiry                     string
		DeletedAt                  string
		DetectedAt                 string
		DisabledAt                 string
	}{
		Data:        data,
		Amount:      formatUSD(data.AmountMicros),
		Limit:       formatUSD(data.LimitMicros),
		GraceEndsAt: formatEventTime(data.GraceEndsAt),
		Expiry:      data.ExpiresAt.UTC().Format("15:04 UTC on 02 Jan 2006"),
		DeletedAt:   formatEventTime(data.DeletedAt),
		DetectedAt:  formatEventTime(data.DetectedAt),
		DisabledAt:  formatEventTime(data.DisabledAt),
	}

	return r.render(name, values)
}

func formatEventTime(value *time.Time) string {
	if value == nil || value.IsZero() {
		return ""
	}
	return value.UTC().Format("15:04 UTC on 02 Jan 2006")
}

func renderHTML(source fs.FS, name string, values any) (string, error) {
	if !templateNamePattern.MatchString(name) {
		return "", fmt.Errorf("invalid template name")
	}

	htmlSource, err := fs.ReadFile(source, "templates/"+name+".html")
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

	if strings.Contains(body.String(), "#ZgotmplZ") {
		return "", fmt.Errorf("unsafe email HTML context")
	}

	if strings.TrimSpace(body.String()) == "" {
		return "", fmt.Errorf("empty email body")
	}

	return body.String(), nil
}

// Keep fractional credits exact down to one microdollar.
func formatUSD(micros *int64) string {
	if micros == nil {
		return ""
	}
	fraction := fmt.Sprintf("%06d", *micros%1_000_000)
	return fmt.Sprintf("$%d.%s%s", *micros/1_000_000, fraction[:2], strings.TrimRight(fraction[2:], "0"))
}

func (r *Renderer) render(name string, values any) (Body, error) {
	html, err := renderHTML(r.templates, name, values)
	if err != nil {
		return Body{}, err
	}
	source, err := fs.ReadFile(r.templates, "templates/"+name+".txt")
	if err != nil {
		return Body{}, err
	}
	tmpl, err := texttemplate.New(name).Option("missingkey=error").Parse(string(source))
	if err != nil {
		return Body{}, err
	}
	var text bytes.Buffer
	if err := tmpl.Execute(&text, values); err != nil {
		return Body{}, err
	}
	if strings.TrimSpace(text.String()) == "" {
		return Body{}, fmt.Errorf("empty plain-text body")
	}
	return Body{Subject: subjects[name], HTML: html, Text: text.String()}, nil
}

func (r *Renderer) VerificationCode(name, code string) (Body, error) {
	switch name {
	case TemplateVerifyEmail, TemplateLoginCode, TemplateRecoveryCode:
		if len(code) != 6 || strings.Trim(code, "0123456789") != "" {
			return Body{}, fmt.Errorf("invalid verification code")
		}
		return r.render(name, struct{ Code string }{code})
	default:
		return Body{}, fmt.Errorf("unsupported verification template")
	}
}
