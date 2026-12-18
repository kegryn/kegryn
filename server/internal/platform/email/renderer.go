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

func (r *Renderer) Render(name string, data Data) (string, error) {
	if err := validateData(name, data); err != nil {
		return "", err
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

	return renderHTML(r.templates, name, values)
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

func (r *Renderer) VerificationCode(code string) (string, error) {
	return renderHTML(r.templates, "verification-code", struct{ Code string }{code})
}
