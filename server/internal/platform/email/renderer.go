package email

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"strings"
	texttemplate "text/template"

)

//go:embed templates/*.html
var templates embed.FS

type Renderer struct{}

func NewRenderer() *Renderer {
	return &Renderer{}
}

func (r *Renderer) Render(name string, data Data) (Message, error) {
	if err := validateData(name, data); err != nil {
		return Message{}, err
	}

	source, err := templates.ReadFile("templates/" + name + ".html")
	if err != nil {
		return Message{}, err
	}

	// Render the subject as text so HTML escaping does not alter the header.
	subjectTemplate, err := texttemplate.New(name).Parse(string(source))
	if err != nil {
		return Message{}, err
	}

	bodyTemplate, err := template.New(name).Parse(string(source))
	if err != nil {
		return Message{}, err
	}

	values := struct {
		Data
		Expiry string
	}{
		Data:   data,
		Expiry: data.ExpiresAt.UTC().Format("15:04 UTC on 02 Jan 2006"),
	}

	var subject bytes.Buffer
	if err := subjectTemplate.ExecuteTemplate(&subject, "subject", values); err != nil {
		return Message{}, err
	}

	subjectValue := strings.TrimSpace(subject.String())
	if subjectValue == "" || strings.ContainsAny(subjectValue, "\r\n") {
		return Message{}, fmt.Errorf("invalid email subject")
	}

	var body bytes.Buffer
	if err := bodyTemplate.ExecuteTemplate(&body, "body", values); err != nil {
		return Message{}, err
	}

	return Message{
		Subject: subjectValue,
		HTML:    body.String(),
	}, nil
}
