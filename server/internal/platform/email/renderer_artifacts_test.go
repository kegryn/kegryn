package email

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestRenderMessage(t *testing.T) {
	source := fstest.MapFS{
		"templates/example.html": {Data: []byte(`{{define "subject"}}Hello {{.Name}}{{end}}{{define "body"}}<p>{{.Name}}</p><a href="{{.URL}}">Review</a>{{end}}`)},
		"templates/example.txt":  {Data: []byte("Hello {{.Name}}\n{{.URL}}")},
	}
	values := map[string]string{"Name": "<script>&", "URL": "https://example.com/?a=1&b=2"}
	message, err := renderMessage(source, "example", values)
	if err != nil {
		t.Fatal(err)
	}
	if message.Subject != "Hello <script>&" || !strings.Contains(message.HTML, "&lt;script&gt;&amp;") || !strings.Contains(message.HTML, "a=1&amp;b=2") || !strings.Contains(message.Text, values["URL"]) {
		t.Fatalf("unexpected message: %+v", message)
	}

	values["Name"] = "Name\r\nBcc: example@example.com"
	if _, err := renderMessage(source, "example", values); err == nil {
		t.Fatal("expected invalid subject error")
	}

	delete(source, "templates/example.txt")
	if _, err := renderMessage(source, "example", values); err == nil {
		t.Fatal("expected missing text template error")
	}
}
