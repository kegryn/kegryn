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

func (r *Renderer) render(name string, values any) (Body, error) {
	if !templateNamePattern.MatchString(name) {
		return Body{}, fmt.Errorf("invalid template name")
	}

	htmlSource, err := fs.ReadFile(r.templates, "templates/"+name+".html")
	if err != nil {
		return Body{}, fmt.Errorf("read email HTML template: %w", err)
	}

	bodyTemplate, err := template.New(name).Option("missingkey=error").Parse(string(htmlSource))
	if err != nil {
		return Body{}, fmt.Errorf("parse email HTML: %w", err)
	}

	var body bytes.Buffer
	if err := bodyTemplate.Execute(&body, values); err != nil {
		return Body{}, fmt.Errorf("render email HTML: %w", err)
	}

	html := body.String()
	if strings.Contains(html, "#ZgotmplZ") {
		return Body{}, fmt.Errorf("unsafe email HTML context")
	}

	if strings.TrimSpace(html) == "" {
		return Body{}, fmt.Errorf("empty email body")
	}

	return Body{Subject: subjects[name], HTML: html}, nil
}

// Keep fractional credits exact down to one microdollar.
func formatUSD(micros *int64) string {
	if micros == nil {
		return ""
	}
	fraction := fmt.Sprintf("%06d", *micros%1_000_000)
	return fmt.Sprintf("$%d.%s%s", *micros/1_000_000, fraction[:2], strings.TrimRight(fraction[2:], "0"))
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
