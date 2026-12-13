package providers

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kegryn/kegryn/server/pkg/apperror"
	"golang.org/x/net/websocket"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (fn roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func TestVerification(t *testing.T) {
	const project = "0163ffce-d11a-4684-981b-192cb270d522"
	v := newVerifier()
	v.client.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.Scheme != "https" || strings.Contains(r.URL.String(), "secret") {
			t.Fatal("unsafe request")
		}
		var body string
		header, key := "Authorization", "secret"
		switch r.URL.Host + r.URL.Path {
		case "api.openai.com/v1/models":
			key = "Bearer secret"
			body = `{"data":[{"id":"gpt-4o"},{"id":"tts-1"},{"id":"gpt-realtime"}]}`
		case "generativelanguage.googleapis.com/v1beta/models/gemini-pro":
			header = "x-goog-api-key"
			body = `{"name":"models/gemini-pro","supportedGenerationMethods":["generateContent"]}`
		case "api.deepgram.com/v1/projects":
			key = "Token secret"
			body = `{"projects":[{"project_id":"` + project + `"}]}`
		case "api.deepgram.com/v1/projects/" + project + "/models":
			key = "Token secret"
			body = `{"stt":[{"name":"nova-3","streaming":true},{"name":"batch"}],"tts":[{"canonical_name":"aura-2-thalia-en"}]}`
		case "streaming.assemblyai.com/v3/token":
			body = `{"token":"temporary"}`
		default:
			t.Fatalf("unexpected endpoint %s", r.URL.Path)
		}
		if r.Header.Get(header) != key {
			t.Fatal("wrong authentication scheme")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	for _, tc := range []struct {
		provider, role, name string
		valid                bool
	}{
		{"openai", "llm", "gpt-4o", true},
		{"openai", "tts", "tts-1", true},
		{"openai", "llm", "gpt-realtime", false},
		{"openai", "tts", "gpt-4o", false},
		{"openai", "llm", "gpt-missing", false},
		{"gemini", "llm", "gemini-pro", true},
		{"deepgram", "stt", "nova-3", true},
		{"deepgram", "stt", "batch", false},
		{"deepgram", "tts", "aura-2-thalia-en", true},
		{"deepgram", "stt", "aura-2-thalia-en", false},
		{"assemblyai", "", "", true},
	} {
		var models []model
		if tc.name != "" {
			models = []model{{Role: tc.role, Model: tc.name}}
		}
		err := v.verify(t.Context(), tc.provider, "secret", models)
		if (err == nil) != tc.valid {
			t.Errorf("%s %s %s: %v", tc.provider, tc.role, tc.name, err)
		}
	}
}

func TestVerificationFailsClosed(t *testing.T) {
	for _, code := range []int{200, 302, 401, 403, 429, 500} {
		calls := 0
		v := newVerifier()
		v.client.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
			calls++
			return &http.Response{
				StatusCode: code,
				Header:     http.Header{"Location": {"https://example.org/"}},
				Body:       io.NopCloser(strings.NewReader("secret")),
			}, nil
		})
		err := v.verify(context.Background(), "openai", "secret", nil)
		var failure *apperror.AppError
		if !errors.As(err, &failure) || strings.Contains(err.Error(), "secret") || calls != 1 {
			t.Fatalf("unsafe result for HTTP %d", code)
		}
		if code != 401 && code != 403 && failure.Status != 503 {
			t.Errorf("expected transient failure for HTTP %d", code)
		}
	}
}

func TestAssemblyAIProbe(t *testing.T) {
	done := make(chan string, 1)
	server := httptest.NewServer(websocket.Handler(func(ws *websocket.Conn) {
		defer ws.Close()
		if err := websocket.Message.Send(ws, `{"type":"Begin","id":"session"}`); err != nil {
			t.Error(err)
		}
		var message string
		if err := websocket.Message.Receive(ws, &message); err != nil {
			t.Error(err)
		}
		done <- message
	}))
	defer server.Close()
	config, err := websocket.NewConfig("ws"+strings.TrimPrefix(server.URL, "http"), server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if err := probeStream(t.Context(), config); err != nil {
		t.Fatal(err)
	}
	if msg := <-done; msg != `{"type":"Terminate"}` {
		t.Fatal("expected immediate termination")
	}
}
